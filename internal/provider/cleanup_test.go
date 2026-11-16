package provider

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/types"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestFixtureAbandonmentPersistsStopAndCessationBeforeDependencies(t *testing.T) {
	ctx := context.Background()
	p, params, _ := fixtureProvider(t)
	addScratch(t, p, params)
	editRecord(t, p, func(r *state.Record) { r.Attempt.Invocation.StopVersion = 1 })
	cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	pod := worker.Pod(r, "", "")
	pod.UID = "worker-uid"
	pod.ResourceVersion = "3"
	pod.Status.Phase = corev1.PodRunning
	_, _ = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
	c := p.Client.(*fake.Clientset)
	failDelete := true
	hold := true
	c.PrependReactor("delete", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		object, e := c.Tracker().Get(corev1.SchemeGroupVersion.WithResource("configmaps"), cm.Namespace, cm.Name)
		if e != nil {
			t.Fatal(e)
		}
		saved, e := state.Decode([]byte(object.(*corev1.ConfigMap).Data["request.json"]))
		if e != nil {
			t.Fatal(e)
		}
		if saved.Attempt.StopRequestedAt == "" {
			t.Fatal("stop request was not durable")
		}
		opts := a.(ktesting.DeleteAction).GetDeleteOptions()
		if opts.GracePeriodSeconds != nil || opts.Preconditions == nil || *opts.Preconditions.UID != pod.UID || opts.Preconditions.ResourceVersion == nil {
			t.Fatal("unsafe stop options")
		}
		if failDelete {
			return true, nil, errors.New("injected delete error")
		}
		if hold {
			return true, nil, nil
		}
		if saved.Attempt.WritersStoppedAt == "" {
			t.Fatal("deleted evidence before cessation")
		}
		return false, nil, nil
	})
	_, _ = c.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Get(ctx, params.Pvc.Name, metav1.GetOptions{})
	_ = c.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Delete(ctx, params.Pvc.Name, metav1.DeleteOptions{})
	for step := 0; step < 3; step++ {
		if e := p.observeRequest(ctx, cm.Name); e == nil {
			t.Fatal("active writer reported clean")
		}
		_, current, e := p.Store.Load(ctx, r.Request)
		if e != nil || current.Attempt.WritersStoppedAt != "" || current.CleanupDiagnostic == nil {
			t.Fatal("lost outstanding obligation", e)
		}
		if _, e = c.CoreV1().PersistentVolumeClaims(r.Attempt.Scratch.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{}); e != nil {
			t.Fatal("scratch removed before cessation")
		}
		failDelete = false
		// A fresh Provider represents restart; persisted state alone drives cleanup.
		p = &Provider{Client: c, Store: p.Store, WorkerImage: p.WorkerImage, WorkerServiceAccount: p.WorkerServiceAccount, StorageClass: p.StorageClass}
	}
	terminate(t, p, pod, "", 143)
	hold = false
	for i := 0; i < 6; i++ {
		_ = p.observeRequest(ctx, cm.Name)
	}
	_, r, e := p.Store.Load(ctx, r.Request)
	if e != nil || !r.ProviderClean() || r.Attempt.WritersStoppedAt == "" || r.CleanupDiagnostic == nil || r.CleanupDiagnostic.Reason != "LibraryPrimeRetained" {
		t.Fatalf("cleanup did not converge: %+v %v", r, e)
	}
	if _, e = c.CoreV1().PersistentVolumes().Get(ctx, "pv", metav1.GetOptions{}); e != nil {
		t.Fatal("output removed")
	}
}

func TestMissingOrReplacedFixtureWriterRetainsDependencies(t *testing.T) {
	for _, replacement := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing", true: "replacement"}[replacement], func(t *testing.T) {
			ctx := context.Background()
			p, params, pod := fixtureProvider(t)
			addScratch(t, p, params)
			if replacement {
				pod.UID = "foreign"
				_, _ = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
			} else {
				_ = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{})
			}
			if e := p.Cleanup(ctx, params); e == nil {
				t.Fatal("ambiguous cessation accepted")
			}
			_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			if _, e := p.Client.CoreV1().PersistentVolumeClaims(r.Attempt.Scratch.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{}); e != nil {
				t.Fatal("scratch lost")
			}
		})
	}
}

func TestObserverRetiresOnlyAfterOperatorResolvesLibraryStorage(t *testing.T) {
	ctx := context.Background()
	p, params, pod := fixtureProvider(t)
	addScratch(t, p, params)
	terminate(t, p, pod, success, 0)
	if done, e := p.Complete(ctx, params); !done || e != nil {
		t.Fatal(e)
	}
	cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	expected, _ := json.Marshal(r.Result)
	cm.ResourceVersion = "1"
	_, _ = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{})
	_ = p.Client.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Delete(ctx, params.Pvc.Name, metav1.DeleteOptions{})
	for i := 0; i < 6; i++ {
		_ = p.observeRequest(ctx, cm.Name)
	}
	_, r, e := p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	actual, _ := json.Marshal(r.Result)
	if string(expected) != string(actual) {
		t.Fatal("accepted result changed")
	}
	_ = p.Client.CoreV1().PersistentVolumeClaims(params.PvcPrime.Namespace).Delete(ctx, params.PvcPrime.Name, metav1.DeleteOptions{})
	if e = p.observeRequest(ctx, cm.Name); e != nil {
		t.Fatal(e)
	}
	_, r, e = p.Store.Load(ctx, r.Request)
	if e != nil || r.CleanupDiagnostic == nil || r.CleanupDiagnostic.Reason != "LibraryVolumeRetained" {
		t.Fatal("retained PV obligation lost", e)
	}
	_ = p.Client.CoreV1().PersistentVolumes().Delete(ctx, "pv", metav1.DeleteOptions{})
	if e = p.observeRequest(ctx, cm.Name); e != nil {
		t.Fatal(e)
	}
	if _, _, e = p.Store.Load(ctx, r.Request); !apierrors.IsNotFound(e) {
		t.Fatal("resolved record not retired", e)
	}
}

func TestRetirementChecksVMAndVMIReplacementNames(t *testing.T) {
	for _, resource := range []schema.GroupVersionResource{worker.VMResource, worker.VMIResource} {
		t.Run(resource.Resource, func(t *testing.T) {
			p, params, _ := fixtureProvider(t)
			_, r, _ := p.Store.Load(context.Background(), identity(params.Pvc))
			r.SchemaVersion = 2
			name := state.Name("worker", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
			obj := &unstructured.Unstructured{Object: map[string]interface{}{"apiVersion": "kubevirt.io/v1", "kind": map[string]string{"virtualmachines": "VirtualMachine", "virtualmachineinstances": "VirtualMachineInstance"}[resource.Resource], "metadata": map[string]interface{}{"namespace": r.Prime.Namespace, "name": name, "uid": "replacement"}}}
			p.VMClient = dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), obj)
			if err := p.retirementRuntimeAbsent(context.Background(), r); err == nil {
				t.Fatal("VM resource presence allowed retirement")
			}
			if err := p.VMClient.Resource(resource).Namespace(r.Prime.Namespace).Delete(context.Background(), name, metav1.DeleteOptions{}); err != nil {
				t.Fatal(err)
			}
			if err := p.retirementRuntimeAbsent(context.Background(), r); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCleanupReplacementDiagnosticsAndTimestamps(t *testing.T) {
	for _, kind := range []string{"worker", "scratch", "copy"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			p, params, pod := fixtureProvider(t)
			scratch := addScratch(t, p, params)
			now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
			p.Now = func() time.Time { return now }
			if kind != "worker" {
				terminate(t, p, pod, success, 0)
			}
			var replace func(string)
			switch kind {
			case "worker":
				replace = func(uid string) {
					pod.UID = types.UID(uid)
					_, _ = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
				}
			case "scratch":
				replace = func(uid string) {
					scratch.UID = types.UID(uid)
					_, _ = p.Client.CoreV1().PersistentVolumeClaims(scratch.Namespace).Update(ctx, scratch, metav1.UpdateOptions{})
				}
			case "copy":
				id := state.Identity{Namespace: "control", Name: "copy", UID: "original-copy"}
				editRecord(t, p, func(r *state.Record) {
					r.Attempt.CredentialCopy = &id
					r.Cleanup.Credentials = "pending"
					name := "auth"
					r.Input.Credential = state.Credential{Mode: "explicit", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", Type: string(corev1.SecretTypeDockerConfigJson)}
					r.InputObservation = &state.InputObservation{Source: state.SourceObservation{State: "present", Namespace: r.Input.Source.Namespace, Name: r.Input.Source.Name, UID: r.Input.Source.UID, Image: r.Input.Image, PullSecretName: &name}, Selection: state.SelectionObservation{Mode: "explicit"}, Credential: state.CredentialObservation{State: "present", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", FingerprintKeyID: installation, FingerprintKeyCheck: strings.Repeat("a", 64), ChangeToken: strings.Repeat("b", 64)}, ObservedAt: r.Attempt.StartedAt}
				})
				_, updated, e := p.Store.Load(ctx, identity(params.Pvc))
				if e != nil {
					t.Fatal(e)
				}
				pod = worker.Pod(updated, "", "")
				pod.UID = "worker-uid"
				_, _ = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
				terminate(t, p, pod, success, 0)
				secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: id.Namespace, Name: id.Name, UID: "replacement"}}
				_, _ = p.Client.CoreV1().Secrets(id.Namespace).Create(ctx, secret, metav1.CreateOptions{})
				replace = func(uid string) {
					secret.UID = types.UID(uid)
					_, _ = p.Client.CoreV1().Secrets(id.Namespace).Update(ctx, secret, metav1.UpdateOptions{})
				}
			}
			replace("replacement")
			reconcile := func() state.Record {
				for i := 0; i < 4; i++ {
					cm, r, e := p.Store.Load(ctx, identity(params.Pvc))
					if e != nil {
						t.Fatal(e)
					}
					_ = p.reconcileCleanup(ctx, cm, r, false)
				}
				_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
				return r
			}
			r := reconcile()
			if r.CleanupDiagnostic == nil || r.CleanupDiagnostic.Reason != "ResourceIdentityMismatch" || r.CleanupDiagnostic.Resource.UID != "replacement" {
				t.Fatalf("missing exact replacement diagnosis: %+v", r.CleanupDiagnostic)
			}
			stamp := r.CleanupDiagnostic.ObservedAt
			now = now.Add(time.Minute)
			r = reconcile()
			if r.CleanupDiagnostic.ObservedAt != stamp {
				t.Fatal("stable diagnosis timestamp changed")
			}
			replace("second-replacement")
			r = reconcile()
			if r.CleanupDiagnostic.Resource.UID != "second-replacement" || r.CleanupDiagnostic.ObservedAt == stamp {
				t.Fatal("changed diagnosis retained old timestamp")
			}
			if r.Result != nil || r.Phase == "succeeded" {
				t.Fatal("diagnosis changed population outcome")
			}
			switch kind {
			case "worker":
				replace("worker-uid")
				terminate(t, p, pod, success, 0)
			case "scratch":
				replace("scratch-uid")
			case "copy":
				_ = p.Client.CoreV1().Secrets("control").Delete(ctx, "copy", metav1.DeleteOptions{})
			}
			now = now.Add(time.Minute)
			r = reconcile()
			if r.CleanupDiagnostic == nil || r.CleanupDiagnostic.Reason == "ResourceIdentityMismatch" {
				t.Fatal("resolved mismatch not replaced by library obligation")
			}
			_ = p.Client.CoreV1().PersistentVolumeClaims("control").Delete(ctx, "prime", metav1.DeleteOptions{})
			r = reconcile()
			if r.CleanupDiagnostic != nil {
				t.Fatalf("resolved diagnostic not cleared: %+v", r.CleanupDiagnostic)
			}
		})
	}
}

func TestStoppedFixtureWithoutCessationRequiresIntervention(t *testing.T) {
	for _, phase := range []corev1.PodPhase{corev1.PodPending, corev1.PodFailed, corev1.PodRunning} {
		t.Run(string(phase), func(t *testing.T) {
			ctx := context.Background()
			p, params, _ := fixtureProvider(t)
			addScratch(t, p, params)
			now := time.Now().UTC()
			p.Now = func() time.Time { return now }
			editRecord(t, p, func(r *state.Record) {
				r.Attempt.Invocation.StopVersion = 1
				r.Attempt.StopRequestedAt = now.Add(-3 * time.Minute).Format(time.RFC3339)
			})
			cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			pod := worker.Pod(r, "", "")
			pod.UID = "worker-uid"
			stamp := metav1.NewTime(now.Add(-3 * time.Minute))
			pod.DeletionTimestamp = &stamp
			pod.Status.Phase = phase
			if phase == corev1.PodRunning {
				pod.Spec.NodeName = "node"
			}
			_, _ = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
			if e := p.reconcileCleanup(ctx, cm, r, false); e == nil {
				t.Fatal("missing cessation accepted")
			}
			_, r, _ = p.Store.Load(ctx, r.Request)
			if r.Attempt.WritersStoppedAt != "" || r.CleanupDiagnostic == nil || r.CleanupDiagnostic.Reason != "WriterCessationRequired" {
				t.Fatal("missing intervention diagnosis")
			}
			actual, e := p.Client.CoreV1().Pods(pod.Namespace).Get(ctx, pod.Name, metav1.GetOptions{})
			if e != nil || !hasWriterFinalizer(actual) {
				t.Fatal("lost writer evidence")
			}
			if _, e = p.Client.CoreV1().PersistentVolumeClaims(r.Attempt.Scratch.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{}); e != nil {
				t.Fatal("deleted dependencies")
			}
		})
	}
}

func TestCleanupProjectionAndClearancePreserveOutcome(t *testing.T) {
	ctx := context.Background()
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	if ready, e := p.Complete(ctx, params); e != nil || !ready {
		t.Fatal(e)
	}
	claim, _ := p.Client.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Get(ctx, params.Pvc.Name, metav1.GetOptions{})
	claim.Annotations["unrelated"] = "preserved"
	_, _ = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(ctx, claim, metav1.UpdateOptions{})
	_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	phase, reason := r.Phase, r.Reason
	accepted, _ := json.Marshal(r.Result)
	for _, diagnostic := range []string{"CleanupPending", "ResourceIdentityMismatch", ""} {
		r.CleanupDiagnostic = nil
		if diagnostic != "" {
			r.CleanupDiagnostic = &state.CleanupDiagnostic{Version: 1, Reason: diagnostic, ObservedAt: time.Now().UTC().Format(time.RFC3339)}
		}
		if e := p.project(ctx, r); e != nil {
			t.Fatal(e)
		}
		claim, _ = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Get(ctx, claim.Name, metav1.GetOptions{})
		if claim.Annotations["unrelated"] != "preserved" || claim.Annotations[state.Prefix+"phase"] != phase || claim.Annotations[state.Prefix+"reason"] != reason || claim.Annotations[state.Prefix+"cleanup-reason"] != diagnostic {
			t.Fatal("projection changed outcome/unrelated metadata")
		}
		if diagnostic == "" {
			if _, exists := claim.Annotations[state.Prefix+"cleanup-reason"]; exists || claim.Annotations[state.Prefix+"cleanup"] == "manual-intervention" {
				t.Fatal("diagnostic projection was not cleared")
			}
		}
		if diagnostic != "" {
			events, _ := p.Client.CoreV1().Events(claim.Namespace).List(ctx, metav1.ListOptions{})
			want := "CleanupRequired"
			if diagnostic == "CleanupPending" {
				want = "CleanupPending"
			}
			found := false
			for _, event := range events.Items {
				if event.Reason == want && event.InvolvedObject.UID == claim.UID {
					found = true
					if event.Type != corev1.EventTypeWarning {
						t.Fatal("cleanup event classification")
					}
				}
			}
			if !found {
				t.Fatal("missing classified cleanup event")
			}
		}
	}
	_, saved, e := p.Store.Load(ctx, identity(params.Pvc))
	if e != nil {
		t.Fatal(e)
	}
	persisted, _ := json.Marshal(saved.Result)
	if string(accepted) != string(persisted) {
		t.Fatal("projection changed accepted outcome")
	}
}
