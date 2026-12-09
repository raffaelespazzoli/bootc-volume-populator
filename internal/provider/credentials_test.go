package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestPreflightDefaultAndAnonymous(t *testing.T) {
	ctx := context.Background()
	password := "one"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if password != "" && (!ok || u != "user" || p != password) {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"schemaVersion":2}`)
	}))
	defer server.Close()
	registry := strings.TrimPrefix(server.URL, "http://")

	t.Run("anonymous", func(t *testing.T) {
		password = ""
		p, params, _ := fixtureProvider(t)
		p.Resolver = source.Resolver{AllowedImage: registry + "/fixture:v1", Insecure: true}
		input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: p.Resolver.AllowedImage}}
		_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
		secret, err := p.preflight(ctx, &r, input)
		if err != nil || secret != nil || r.Input.Credential.Mode != "anonymous" || r.InputObservation.Selection.Mode != "anonymous" {
			t.Fatalf("anonymous preflight: %v mode=%s", err, r.Input.Credential.Mode)
		}
	})

	t.Run("default", func(t *testing.T) {
		password = "one"
		p, params, _ := fixtureProvider(t)
		p.SourcePullSecretName = "auth"
		p.Resolver = source.Resolver{AllowedImage: registry + "/fixture:v1", Insecure: true}
		secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "control", Name: "auth", UID: "secret-uid", ResourceVersion: "1"}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"one"}}}`, registry))}}
		if _, err := p.Client.CoreV1().Secrets("control").Create(ctx, secret, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: p.Resolver.AllowedImage}}
		_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
		got, err := p.preflight(ctx, &r, input)
		if err != nil || got == nil || r.Input.Credential.Mode != "default" || r.Input.Credential.Name != "auth" || r.Input.Credential.UID != "" {
			t.Fatalf("default preflight: %v cred=%+v", err, r.Input.Credential)
		}
		password = "two"
		secret.Data[corev1.DockerConfigJsonKey] = []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"two"}}}`, registry))
		secret.ResourceVersion = "2"
		if _, err := p.Client.CoreV1().Secrets("control").Update(ctx, secret, metav1.UpdateOptions{}); err != nil {
			t.Fatal(err)
		}
		next := r
		if _, err := p.preflight(ctx, &next, input); err != nil || next.InputObservation.Credential.State != "present" {
			t.Fatalf("reread after rotation: %v", err)
		}
		if state.Corrected(r.InputObservation, next.InputObservation) {
			t.Fatal("same selection must not Corrected after byte rotation")
		}
	})
}

func TestDeniedDefaultSecretNeverFallsBack(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	p.SourcePullSecretName = "denied"
	p.Client.(*fake.Clientset).PrependReactor("get", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() != "control" || a.(ktesting.GetAction).GetName() != "denied" {
			t.Fatal("fallback or broad read")
		}
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "denied", fmt.Errorf("canary"))
	})
	_, r, _ := p.Store.Load(context.Background(), identity(params.Pvc))
	_, err := p.preflight(context.Background(), &r, api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source"}, Spec: api.BootcImageSpec{Image: "registry.test/fixture:v1"}})
	if err != credentials.ErrUnavailable || r.InputObservation.Credential.State != "inaccessible" {
		t.Fatal("unsafe denial", err)
	}
	for _, a := range p.Client.(*fake.Clientset).Actions() {
		if a.GetVerb() == "create" && a.GetResource().Resource == "secrets" {
			t.Fatal("unauthorized copy")
		}
	}
}

func TestSelectedSecretTransientReadPreservesAttempt(t *testing.T) {
	for name, readErr := range map[string]error{
		"network":      fmt.Errorf("network credential-canary"),
		"unauthorized": apierrors.NewUnauthorized("credential-canary"),
		"throttled":    apierrors.NewTooManyRequests("credential-canary", 1),
		"unavailable":  apierrors.NewServiceUnavailable("credential-canary"),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				u, p, ok := r.BasicAuth()
				if !ok || u != "user" || p != "pass" {
					w.WriteHeader(401)
					return
				}
				fmt.Fprint(w, `{"schemaVersion":2}`)
			}))
			defer server.Close()
			host := strings.TrimPrefix(server.URL, "http://")
			p, params, pod := fixtureProvider(t)
			p.SourcePullSecretName = "auth"
			p.Resolver = source.Resolver{AllowedImage: host + "/fixture:v1", Insecure: true}
			p.Client.CoreV1().Pods("control").Delete(ctx, pod.Name, metav1.DeleteOptions{})
			editRecord(t, p, func(r *state.Record) {
				r.Input = nil
				r.Attempt.Worker = nil
				r.Attempt.Scratch = nil
				r.Attempt.State = "reserved"
				r.Cleanup.Worker = "not-created"
				r.Cleanup.Scratch = "not-created"
			})
			class := "standard"
			for _, claim := range []*corev1.PersistentVolumeClaim{params.Pvc, params.PvcPrime} {
				claim.Spec.StorageClassName = &class
				claim.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}
				claim.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}
				p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(ctx, claim, metav1.UpdateOptions{})
			}
			params.StorageClass = &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: class}}
			input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: p.Resolver.AllowedImage}}
			obj, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(&input)
			params.Unstructured = &unstructured.Unstructured{Object: obj}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "control", Name: "auth", UID: "source-secret", ResourceVersion: "1"}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"pass"}}}`, host))}}
			p.Client.CoreV1().Secrets("control").Create(ctx, secret, metav1.CreateOptions{})
			client := p.Client.(*fake.Clientset)
			failing := true
			client.PrependReactor("get", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
				if failing && a.GetNamespace() == "control" && a.(ktesting.GetAction).GetName() == "auth" {
					return true, nil, readErr
				}
				return false, nil, nil
			})
			client.PrependReactor("create", "persistentvolumeclaims", func(a ktesting.Action) (bool, runtime.Object, error) {
				a.(ktesting.CreateAction).GetObject().(*corev1.PersistentVolumeClaim).UID = "scratch"
				return false, nil, nil
			})
			client.PrependReactor("create", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
				a.(ktesting.CreateAction).GetObject().(*corev1.Pod).UID = "worker"
				return false, nil, nil
			})
			_, before, _ := p.Store.Load(ctx, identity(params.Pvc))
			for i := 0; i < 2; i++ {
				err := p.Populate(ctx, params)
				if err == nil || strings.Contains(err.Error(), "canary") {
					t.Fatal("unsanitized read error", err)
				}
				_, after, e := p.Store.Load(ctx, before.Request)
				if e != nil || after.Cycle.AttemptsStarted != before.Cycle.AttemptsStarted || after.Attempt.State != before.Attempt.State {
					t.Fatal("transient read changed durable state", e)
				}
			}
			failing = false
			if err := p.Populate(ctx, params); err != nil {
				t.Fatal("recovered read failed", err)
			}
			_, after, err := p.Store.Load(ctx, before.Request)
			if err != nil || after.Cycle.AttemptsStarted != 1 || after.Attempt.State != "running" || after.Input == nil {
				t.Fatal("retry lost state/budget", err)
			}
		})
	}
}

func TestRetainedPreflightResolverPolicySurvivesAdmissionModeChange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"schemaVersion":2}`) }))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	fixtureImage, guestImage := host+"/fixture:v1", host+"/guest:v1"
	for _, image := range []string{fixtureImage, guestImage} {
		t.Run(image, func(t *testing.T) {
			p, params, _ := fixtureProvider(t)
			p.Resolver = source.Resolver{AllowedImage: fixtureImage, Insecure: true}
			guest := source.Resolver{AllowedImage: guestImage, Insecure: true}
			p.GuestResolver = &guest
			_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			r.SchemaVersion = 1
			input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: image}}
			_, err = p.preflight(context.Background(), &r, input)
			if image == fixtureImage {
				if err != nil || r.Input == nil || !strings.HasPrefix(r.Input.ResolvedDigest, strings.TrimSuffix(image, ":v1")+"@sha256:") {
					t.Fatal("retained policy not used", err)
				}
			} else if err == nil || err.Error() != "UnsupportedConfiguration" {
				t.Fatal("wrong runtime policy admitted source", err)
			}
		})
	}
}
