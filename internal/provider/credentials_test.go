package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestPreflightSelectionRotationAndCopyRecovery(t *testing.T) {
	ctx := context.Background()
	password := "one"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		if u != "user" || p != password {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"schemaVersion":2}`)
	}))
	defer server.Close()
	registry := strings.TrimPrefix(server.URL, "http://")
	for _, mode := range []string{"explicit", "default"} {
		t.Run(mode, func(t *testing.T) {
			password = "one"
			p, params, _ := fixtureProvider(t)
			p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("k", 32))}
			p.Resolver = source.Resolver{AllowedImage: registry + "/fixture:v1", Insecure: true}
			input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: p.Resolver.AllowedImage}}
			ns := "control"
			if mode == "explicit" {
				ns = "tenant"
				input.Spec.PullSecretRef = &api.SecretReference{Name: "auth"}
			} else {
				p.SourcePullSecretName = "auth"
			}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "auth", UID: "secret-uid", ResourceVersion: "1"}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"one"}}}`, registry))}}
			p.Client.CoreV1().Secrets(ns).Create(ctx, secret, metav1.CreateOptions{})
			_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			selected, err := p.preflight(ctx, &r, input)
			if err != nil || r.Input.Credential.Mode != mode {
				t.Fatalf("preflight %v", err)
			}
			firstToken := r.InputObservation.Credential.ChangeToken
			p.Client.(*fake.Clientset).PrependReactor("create", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
				s := a.(ktesting.CreateAction).GetObject().(*corev1.Secret)
				s.UID = "copy-uid"
				s.ResourceVersion = "1"
				return false, nil, nil
			})
			if err = p.ensureCopy(ctx, &r, selected); err != nil {
				t.Fatal(err)
			}
			if mode == "explicit" && r.Attempt.CredentialCopy == nil {
				t.Fatal("copy missing")
			}
			if mode == "explicit" {
				copySecret, _ := p.Client.CoreV1().Secrets("control").Get(ctx, p.copyName(r), metav1.GetOptions{})
				copySecret.UID = "foreign-uid"
				p.Client.CoreV1().Secrets("control").Update(ctx, copySecret, metav1.UpdateOptions{})
				if err = p.ensureCopy(ctx, &r, nil); err != state.ErrRecovery {
					t.Fatal("replacement copy adopted")
				}
				copySecret.UID = "copy-uid"
				p.Client.CoreV1().Secrets("control").Update(ctx, copySecret, metav1.UpdateOptions{})
			}
			if mode == "default" && r.Attempt.CredentialCopy != nil {
				t.Fatal("default copied")
			}
			// Reload accepted input from durable state as a fresh controller instance.
			editRecord(t, p, func(stored *state.Record) { *stored = r })
			activePod := worker.Pod(r, "", "")
			activePod.UID = "worker-uid"
			if _, err = p.Client.CoreV1().Pods("control").Update(ctx, activePod, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			addScratch(t, p, params)
			p = &Provider{Client: p.Client, Store: p.Store, CredentialKey: p.CredentialKey, Resolver: p.Resolver, SourcePullSecretName: p.SourcePullSecretName}
			_, r, err = p.Store.Load(ctx, r.Request)
			if err != nil {
				t.Fatal(err)
			}
			acceptedDigest := r.Input.ResolvedDigest
			acceptedCopy := r.Attempt.CredentialCopy
			// Rotation is out of band and does not change an accepted explicit copy.
			password = "two"
			secret.Data[corev1.DockerConfigJsonKey] = []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"two"}}}`, registry))
			secret.ResourceVersion = "2"
			p.Client.CoreV1().Secrets(ns).Update(ctx, secret, metav1.UpdateOptions{})
			if err = p.ensureCopy(ctx, &r, nil); err != nil {
				t.Fatal("rotation altered accepted copy", err)
			}
			if err = p.Populate(ctx, params); err != nil {
				t.Fatal("accepted attempt failed after restart/rotation", err)
			}
			_, r, err = p.Store.Load(ctx, r.Request)
			if err != nil {
				t.Fatal(err)
			}
			if r.Input.ResolvedDigest != acceptedDigest || !reflect.DeepEqual(r.Attempt.CredentialCopy, acceptedCopy) {
				t.Fatal("restart changed accepted input")
			}
			if mode == "default" {
				pod := worker.Pod(r, "", "")
				current, e := p.Client.CoreV1().Secrets(ns).Get(ctx, pod.Spec.Volumes[2].Secret.SecretName, metav1.GetOptions{})
				if e != nil {
					t.Fatal(e)
				}
				auth, e := credentials.Parse(current, registry)
				if e != nil {
					t.Fatal(e)
				}
				resolved, e := p.Resolver.ResolveWithAuth(ctx, input.Spec, auth)
				if e != nil || resolved != acceptedDigest {
					t.Fatal("late default rotation rejected", e)
				}
			}
			next := r
			if _, err = p.preflight(ctx, &next, input); err != nil || next.InputObservation.Credential.ChangeToken == firstToken {
				t.Fatal("new preflight reused cached credentials", err)
			}
			if r.InputObservation.CheckKey(credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("z", 32))}) != state.ErrRecovery {
				t.Fatal("reused keyId accepted")
			}
		})
	}
}
func TestDeniedSecretReadNeverFallsBack(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("k", 32))}
	p.SourcePullSecretName = "default"
	p.Client.(*fake.Clientset).PrependReactor("get", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() != "tenant" || a.(ktesting.GetAction).GetName() != "denied" {
			t.Fatal("fallback or broad read")
		}
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "denied", fmt.Errorf("canary"))
	})
	_, r, _ := p.Store.Load(context.Background(), identity(params.Pvc))
	_, err := p.preflight(context.Background(), &r, api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source"}, Spec: api.BootcImageSpec{Image: "registry.test/fixture:v1", PullSecretRef: &api.SecretReference{Name: "denied"}}})
	if err != credentials.ErrUnavailable || r.InputObservation.Credential.State != "inaccessible" {
		t.Fatal("unsafe denial", err)
	}
	for _, a := range p.Client.(*fake.Clientset).Actions() {
		if a.GetVerb() == "create" && a.GetResource().Resource == "secrets" {
			t.Fatal("unauthorized copy")
		}
	}
}

func TestOwnedCopyCleanupAndKeyLoss(t *testing.T) {
	ctx := context.Background()
	p, params, _ := fixtureProvider(t)
	addScratch(t, p, params)
	p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("k", 32))}
	cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "auth", UID: "source-secret", ResourceVersion: "1"}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"registry.test":{"username":"user","password":"canary"}}}`)}}
	p.Client.CoreV1().Secrets("tenant").Create(ctx, secret, metav1.CreateOptions{})
	token, _ := p.CredentialKey.Token(installation, r.Request.Namespace, r.Request.UID, secret)
	name := "auth"
	r.Input.Credential = state.Credential{Mode: "explicit", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", Type: string(secret.Type)}
	r.InputObservation = &state.InputObservation{Source: state.SourceObservation{State: "present", Namespace: "tenant", Name: "source", UID: "source-uid", Image: r.Input.Image, PullSecretName: &name}, Selection: state.SelectionObservation{Mode: "explicit"}, Credential: state.CredentialObservation{State: "present", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", FingerprintKeyID: installation, FingerprintKeyCheck: p.CredentialKey.Check(), ChangeToken: token}, ObservedAt: r.Attempt.StartedAt}
	p.Client.(*fake.Clientset).PrependReactor("create", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
		s := a.(ktesting.CreateAction).GetObject().(*corev1.Secret)
		s.UID = "copy-uid"
		s.ResourceVersion = "1"
		return false, nil, nil
	})
	if err := p.ensureCopy(ctx, &r, secret); err != nil {
		t.Fatal(err)
	}
	// Replace fixture pod with the expected credential invocation.
	pod := worker.Pod(r, "", "")
	pod.UID = "worker-uid"
	p.Client.CoreV1().Pods("control").Update(ctx, pod, metav1.UpdateOptions{})
	data, _ := json.Marshal(r)
	cm.Data["request.json"] = string(data)
	if _, err := p.Client.CoreV1().ConfigMaps("control").Update(ctx, cm, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	old := p.CredentialKey
	p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("z", 32))}
	if err := p.Populate(ctx, params); err != state.ErrRecovery {
		t.Fatal("key mismatch not blocked", err)
	}
	_, after, _ := p.Store.Load(ctx, r.Request)
	if after.Cycle != r.Cycle || after.Attempt.State != r.Attempt.State {
		t.Fatal("key mismatch mutated budget/state")
	}
	terminate(t, p, pod, success, 0)
	if done, err := p.Complete(ctx, params); err != nil || !done {
		t.Fatal("key replacement discarded completed worker evidence", err)
	}
	_, verified, err := p.Store.Load(ctx, r.Request)
	if err != nil || verified.Result == nil || verified.Cycle.AttemptsStarted != 1 {
		t.Fatal("completion evidence/budget lost")
	}
	p.CredentialKey = old
	for i := 0; i < 5; i++ {
		_ = p.Cleanup(ctx, params)
	}
	if _, err := p.Client.CoreV1().Secrets("tenant").Get(ctx, "auth", metav1.GetOptions{}); err != nil {
		t.Fatal("deleted original")
	}
	if _, err := p.Client.CoreV1().Secrets("control").Get(ctx, p.copyName(r), metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatal("owned copy retained", err)
	}
}

func TestSelectedSecretTransientReadPreservesAttempt(t *testing.T) {
	for name, readErr := range map[string]error{
		"network":      errors.New("network credential-canary"),
		"unauthorized": apierrors.NewUnauthorized("credential-canary"),
		"throttled":    apierrors.NewTooManyRequests("credential-canary", 1),
		"unavailable":  apierrors.NewServiceUnavailable("credential-canary"),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"schemaVersion":2}`) }))
			defer server.Close()
			host := strings.TrimPrefix(server.URL, "http://")
			p, params, pod := fixtureProvider(t)
			p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("k", 32))}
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
			input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: p.Resolver.AllowedImage, PullSecretRef: &api.SecretReference{Name: "auth"}}}
			obj, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(&input)
			params.Unstructured = &unstructured.Unstructured{Object: obj}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "auth", UID: "source-secret", ResourceVersion: "1"}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"pass"}}}`, host))}}
			p.Client.CoreV1().Secrets("tenant").Create(ctx, secret, metav1.CreateOptions{})
			client := p.Client.(*fake.Clientset)
			failing := true
			client.PrependReactor("get", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
				if failing && a.GetNamespace() == "tenant" {
					return true, nil, readErr
				}
				return false, nil, nil
			})
			client.PrependReactor("create", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
				s := a.(ktesting.CreateAction).GetObject().(*corev1.Secret)
				s.UID = "copy"
				s.ResourceVersion = "1"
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
				if e != nil || !reflect.DeepEqual(before, after) {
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

func TestCredentialCopyCreateWriteWindowAndReadRecovery(t *testing.T) {
	ctx := context.Background()
	p, params, pod := fixtureProvider(t)
	p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("k", 32))}
	p.Client.CoreV1().Pods("control").Delete(ctx, pod.Name, metav1.DeleteOptions{})
	_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	r.Attempt.Worker = nil
	r.Attempt.Scratch = nil
	r.Attempt.State = "reserved"
	r.Cleanup.Worker = "not-created"
	r.Cleanup.Scratch = "not-created"
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "auth", UID: "source-secret", ResourceVersion: "1"}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"registry.test":{"username":"user","password":"canary"}}}`)}}
	p.Client.CoreV1().Secrets("tenant").Create(ctx, secret, metav1.CreateOptions{})
	name := "auth"
	token, _ := p.CredentialKey.Token(installation, r.Request.Namespace, r.Request.UID, secret)
	r.Input.Credential = state.Credential{Mode: "explicit", Namespace: "tenant", Name: name, UID: string(secret.UID), ResourceVersion: "1", Type: string(secret.Type)}
	r.InputObservation = &state.InputObservation{Source: state.SourceObservation{State: "present", Namespace: "tenant", Name: "source", UID: "source-uid", Image: r.Input.Image, PullSecretName: &name}, Selection: state.SelectionObservation{Mode: "explicit"}, Credential: state.CredentialObservation{State: "present", Namespace: "tenant", Name: name, UID: string(secret.UID), ResourceVersion: "1", FingerprintKeyID: installation, FingerprintKeyCheck: p.CredentialKey.Check(), ChangeToken: token}, ObservedAt: r.Attempt.StartedAt}
	editRecord(t, p, func(stored *state.Record) { *stored = r })
	client := p.Client.(*fake.Clientset)
	client.PrependReactor("create", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
		s := a.(ktesting.CreateAction).GetObject().(*corev1.Secret)
		s.UID = "owned-copy"
		s.ResourceVersion = "1"
		return false, nil, nil
	})
	failWrite := true
	client.PrependReactor("update", "configmaps", func(a ktesting.Action) (bool, runtime.Object, error) {
		cm := a.(ktesting.UpdateAction).GetObject().(*corev1.ConfigMap)
		next, err := state.Decode([]byte(cm.Data["request.json"]))
		if err != nil {
			t.Fatal(err)
		}
		if failWrite && next.Attempt.CredentialCopy != nil {
			return true, nil, errors.New("injected identity save failure")
		}
		return false, nil, nil
	})
	if err := p.Populate(ctx, params); err == nil {
		t.Fatal("identity save failure ignored")
	}
	cm, before, err := p.Store.Load(ctx, r.Request)
	if err != nil || before.Attempt.CredentialCopy != nil {
		t.Fatal("copy identity persisted despite failed save")
	}
	copySecret, err := client.CoreV1().Secrets("control").Get(ctx, p.copyName(r), metav1.GetOptions{})
	if err != nil || copySecret.UID != "owned-copy" {
		t.Fatal("create did not succeed", err)
	}
	foreign := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "control", Name: "unrelated", UID: "foreign"}}
	client.CoreV1().Secrets("control").Create(ctx, foreign, metav1.CreateOptions{})
	readErr := errors.New("copy read credential-canary")
	failRead := true
	client.PrependReactor("get", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
		if failRead && a.GetNamespace() == "control" && a.(ktesting.GetAction).GetName() == p.copyName(r) {
			return true, nil, readErr
		}
		return false, nil, nil
	})
	if _, _, err := p.recoverResources(ctx, cm, before); err != readErr {
		t.Fatal("internal read error lost", err)
	}
	client.CoreV1().PersistentVolumeClaims("tenant").Delete(ctx, "claim", metav1.DeleteOptions{})
	failWrite = false
	p.observeOnce(ctx)
	_, after, err := p.Store.Load(ctx, r.Request)
	after.Prime.PV = before.Prime.PV
	after.CleanupDiagnostic = before.CleanupDiagnostic
	after.Cleanup = before.Cleanup
	after.Revision = before.Revision
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("read error changed population state", err)
	}
	failRead = false
	for i := 0; i < 5; i++ {
		p.observeOnce(ctx)
	}
	_, after, err = p.Store.Load(ctx, r.Request)
	if err != nil || after.Attempt.CredentialCopy == nil || after.Attempt.CredentialCopy.UID != "owned-copy" || after.Cleanup.Credentials != "complete" || after.Cycle.AttemptsStarted != before.Cycle.AttemptsStarted {
		t.Fatalf("copy recovery failed: %+v %v", after, err)
	}
	if _, err = client.CoreV1().Secrets("control").Get(ctx, p.copyName(r), metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatal("owned copy retained")
	}
	for _, s := range []*corev1.Secret{secret, foreign} {
		if _, err = client.CoreV1().Secrets(s.Namespace).Get(ctx, s.Name, metav1.GetOptions{}); err != nil {
			t.Fatal("unowned/source Secret deleted", err)
		}
	}
}

func TestRetainedPreflightResolverPolicySurvivesAdmissionModeChange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"schemaVersion":2}`) }))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	fixtureImage, guestImage := host+"/fixture:v1", host+"/guest:v1"
	for _, version := range []int{1, 2, 3} {
		for _, image := range []string{fixtureImage, guestImage} {
			t.Run(fmt.Sprintf("schema%d/%s", version, image), func(t *testing.T) {
				p, params, _ := fixtureProvider(t)
				p.Resolver = source.Resolver{AllowedImage: fixtureImage, Insecure: true}
				guest := source.Resolver{AllowedImage: guestImage, Insecure: true}
				p.GuestResolver = &guest
				p.VMConfig = nil
				p.ApplianceConfig = nil
				_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
				if err != nil {
					t.Fatal(err)
				}
				r.SchemaVersion = version
				input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "source", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: image}}
				_, err = p.preflight(context.Background(), &r, input)
				allowed := (version == 1 && image == fixtureImage) || (version != 1 && image == guestImage)
				if allowed {
					if err != nil || r.Input == nil || !strings.HasPrefix(r.Input.ResolvedDigest, strings.TrimSuffix(image, ":v1")+"@sha256:") {
						t.Fatal("retained policy not used", err)
					}
				} else if err == nil || err.Error() != "UnsupportedConfiguration" {
					t.Fatal("wrong runtime policy admitted source", err)
				}
			})
		}
	}
}
