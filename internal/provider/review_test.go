package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func editRecord(t *testing.T, p *Provider, change func(*state.Record)) {
	t.Helper()
	cm, r, err := p.Store.Load(context.Background(), state.Identity{Namespace: "tenant", Name: "claim", UID: "claim-uid"})
	if err != nil {
		t.Fatal(err)
	}
	change(&r)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	cm.Data["request.json"] = string(data)
	if _, err = p.Client.CoreV1().ConfigMaps("control").Update(context.Background(), cm, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
}
func noPodCreates(t *testing.T, p *Provider) {
	t.Helper()
	for _, a := range p.Client.(*fake.Clientset).Actions() {
		if a.GetVerb() == "create" && a.GetResource().Resource == "pods" {
			t.Fatal("unexpected writer creation")
		}
	}
}

func TestReplacedRecordedScratchCannotLaunchWriter(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	scratch := addScratch(t, p, params)
	if err := p.Client.CoreV1().Pods("control").Delete(context.Background(), pod.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	editRecord(t, p, func(r *state.Record) {
		r.Attempt.Worker = nil
		r.Attempt.State = "reserved"
		r.Cleanup.Worker = "not-created"
	})
	scratch.UID = "replacement"
	if _, err := p.Client.CoreV1().PersistentVolumeClaims("control").Update(context.Background(), scratch, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	p.Client.(*fake.Clientset).ClearActions()
	if err := p.Populate(context.Background(), params); err != state.ErrRecovery {
		t.Fatalf("expected recovery, got %v", err)
	}
	noPodCreates(t, p)
}

func TestRecordedInvocationSurvivesConfigurationChange(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	addScratch(t, p, params)
	p.WorkerImage = "different.test/worker@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	p.WorkerServiceAccount = "different"
	p.StorageClass = "different"
	p.Client.(*fake.Clientset).ClearActions()
	if err := p.Populate(context.Background(), params); err != nil {
		t.Fatal(err)
	}
	noPodCreates(t, p)
	terminate(t, p, pod, success, 0)
	if done, err := p.Complete(context.Background(), params); err != nil || !done {
		t.Fatalf("frozen completion: %t %v", done, err)
	}
}

func TestMissingRecordedWorkerNeverRecreated(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	addScratch(t, p, params)
	if err := p.Client.CoreV1().Pods("control").Delete(context.Background(), pod.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	p.Client.(*fake.Clientset).ClearActions()
	for i := 0; i < 3; i++ {
		_ = p.Populate(context.Background(), params)
	}
	noPodCreates(t, p)
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Phase != "failed" || r.Cycle.AttemptsStarted != 1 || r.Attempt.Worker.UID != string(pod.UID) {
		t.Fatalf("lost guard/identity: %+v", r)
	}
}

func TestRecoverCreateThenSaveFailureBeforeAbandonmentCleanup(t *testing.T) {
	for _, window := range []string{"scratch", "worker"} {
		t.Run(window, func(t *testing.T) {
			p, params, pod := fixtureProvider(t)
			terminate(t, p, pod, success, 0)
			scratch := addScratch(t, p, params)
			// Existing API objects represent successful creates whose record write failed.
			editRecord(t, p, func(r *state.Record) {
				r.Attempt.State = "reserved"
				r.Attempt.Worker = nil
				r.Cleanup.Worker = "not-created"
				if window == "scratch" {
					r.Attempt.Scratch = nil
					r.Cleanup.Scratch = "not-created"
				}
			})
			if window == "scratch" {
				if err := p.Client.CoreV1().Pods("control").Delete(context.Background(), pod.Name, metav1.DeleteOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.Client.CoreV1().PersistentVolumeClaims("tenant").Delete(context.Background(), "claim", metav1.DeleteOptions{}); err != nil {
				t.Fatal(err)
			}
			blocked := true
			client := p.Client.(*fake.Clientset)
			client.PrependReactor("update", "configmaps", func(ktesting.Action) (bool, runtime.Object, error) {
				if blocked {
					return true, nil, state.ErrRecovery
				}
				return false, nil, nil
			})
			client.ClearActions()
			p.observeOnce(context.Background())
			for _, a := range client.Actions() {
				if a.GetVerb() == "delete" {
					t.Fatal("deleted before recovered identities persisted")
				}
			}
			blocked = false
			client.ClearActions()
			for i := 0; i < 5; i++ {
				p.observeOnce(context.Background())
			}
			_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			if r.Attempt.Scratch == nil || r.Attempt.Scratch.UID != string(scratch.UID) || r.Cleanup.Scratch != "complete" || r.Cleanup.Worker != "complete" {
				t.Fatalf("orphan cleanup incomplete: %+v", r)
			}
			if window == "worker" && r.Attempt.Worker.UID != string(pod.UID) {
				t.Fatal("worker identity not recovered")
			}
			writerGone := window == "scratch"
			for _, a := range client.Actions() {
				if a.GetVerb() == "get" && a.GetResource().Resource == "pods" {
					writerGone = true
				}
				if a.GetVerb() == "delete" && a.GetResource().Resource == "persistentvolumeclaims" && !writerGone {
					t.Fatal("scratch deleted before writer checked")
				}
			}
		})
	}
}

func TestVerifiedDeletionCleansProviderResourcesPreservingOutput(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	addScratch(t, p, params)
	terminate(t, p, pod, success, 0)
	if done, err := p.Complete(context.Background(), params); err != nil || !done {
		t.Fatal(err)
	}
	if err := p.Client.CoreV1().PersistentVolumeClaims("tenant").Delete(context.Background(), "claim", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		p.observeOnce(context.Background())
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Result == nil || r.Cleanup.Worker != "complete" || r.Cleanup.Scratch != "complete" {
		t.Fatalf("verified deletion cleanup: %+v", r)
	}
	if _, err := p.Client.CoreV1().PersistentVolumeClaims("control").Get(context.Background(), "prime", metav1.GetOptions{}); err != nil {
		t.Fatal("prime deleted")
	}
	if _, err := p.Client.CoreV1().PersistentVolumes().Get(context.Background(), "pv", metav1.GetOptions{}); err != nil {
		t.Fatal("PV deleted")
	}
	p.Client.(*fake.Clientset).ClearActions()
	for i := 0; i < 3; i++ {
		p.observeOnce(context.Background())
	}
	for _, a := range p.Client.(*fake.Clientset).Actions() {
		if a.GetVerb() == "update" || a.GetVerb() == "patch" || a.GetVerb() == "create" || a.GetVerb() == "delete" {
			t.Fatal("write after cleanup convergence")
		}
	}
}

func TestFailureClassification(t *testing.T) {
	for _, category := range []string{"RegistryUnavailable", "CredentialRejected", "ConversionFailed", "InternalError"} {
		t.Run(category, func(t *testing.T) {
			p, params, pod := fixtureProvider(t)
			terminate(t, p, pod, `{"schemaVersion":1,"outcome":"failed","stage":"pulling","category":"`+category+`"}`, 1)
			if done, _ := p.Complete(context.Background(), params); done {
				t.Fatal("failure succeeded")
			}
			_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			expected := category
			if category == "InternalError" {
				expected = "StateRecoveryRequired"
			}
			if r.Reason != expected || r.Failure.Stage != "pulling" || r.Failure.Category != category || r.Cycle.AttemptsStarted != 1 {
				t.Fatalf("failure detail lost: %+v", r)
			}
		})
	}
	for _, reason := range []string{"Evicted", "UnknownFailure"} {
		t.Run(reason, func(t *testing.T) {
			p, params, pod := fixtureProvider(t)
			pod.Status.Phase = corev1.PodFailed
			pod.Status.Reason = reason
			if _, err := p.Client.CoreV1().Pods("control").UpdateStatus(context.Background(), pod, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			if done, err := p.Complete(context.Background(), params); done || err == nil {
				t.Fatal("terminal prestart failure left pending")
			}
			_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			expected := "StateRecoveryRequired"
			if reason == "Evicted" {
				expected = "WorkerInterrupted"
			}
			if r.Reason != expected || !r.Cycle.Terminal || r.Cycle.AttemptsStarted != 1 {
				t.Fatalf("bad terminal handling: %+v", r)
			}
		})
	}
}

func TestUnusableRecordRepairsForgedSuccessWithoutWork(t *testing.T) {
	for _, mode := range []string{"malformed", "conflicting", "wrong-original-uid"} {
		t.Run(mode, func(t *testing.T) {
			p, params, _ := fixtureProvider(t)
			cm, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			cm.Annotations = map[string]string{state.Prefix + "request-namespace": "tenant", state.Prefix + "request-name": "claim"}
			if mode == "conflicting" {
				r.Request.UID = "conflict"
				data, _ := json.Marshal(r)
				cm.Data["request.json"] = string(data)
			} else {
				cm.Data["request.json"] = "{"
			}
			if _, err = p.Client.CoreV1().ConfigMaps("control").Update(context.Background(), cm, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			if mode == "wrong-original-uid" {
				claim := params.Pvc.DeepCopy()
				claim.UID = "replacement"
				if _, err = p.Client.CoreV1().PersistentVolumeClaims("tenant").Update(context.Background(), claim, metav1.UpdateOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			p.Client.(*fake.Clientset).ClearActions()
			p.observeOnce(context.Background())
			noPodCreates(t, p)
			claim, err := p.Client.CoreV1().PersistentVolumeClaims("tenant").Get(context.Background(), "claim", metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if mode != "wrong-original-uid" && (claim.Annotations[state.Prefix+"reason"] != "StateRecoveryRequired" || claim.Annotations[state.Prefix+"phase"] != "failed") {
				t.Fatal("forged success was left visible")
			}
			if mode == "wrong-original-uid" && claim.Annotations[state.Prefix+"phase"] != "succeeded" {
				t.Fatal("unrelated replacement claim changed")
			}
			for _, a := range p.Client.(*fake.Clientset).Actions() {
				if a.GetVerb() == "delete" || a.GetVerb() == "update" && a.GetResource().Resource == "configmaps" {
					t.Fatal("unusable record authorized work")
				}
			}
		})
	}
}

func TestLegacyVerifiedResultStillCompletesWithoutInvocation(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	if done, err := p.Complete(context.Background(), params); err != nil || !done {
		t.Fatal(err)
	}
	editRecord(t, p, func(r *state.Record) {
		r.Attempt.Invocation = nil
		r.Cleanup.Worker = "complete"
		r.Cleanup.Scratch = "complete"
	})
	p.WorkerImage = "changed"
	p.WorkerServiceAccount = "changed"
	if done, err := p.Complete(context.Background(), params); err != nil || !done {
		t.Fatalf("legacy result discarded: %t %v", done, err)
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil || r.Cycle.AttemptsStarted != 1 || r.Result == nil {
		t.Fatal("legacy budget/result changed")
	}
}

func TestPopulateCreateWriteWindowsRecoveredAfterDeletion(t *testing.T) {
	for _, window := range []string{"scratch", "worker"} {
		t.Run(window, func(t *testing.T) {
			p, params, pod := fixtureProvider(t)
			if err := p.Client.CoreV1().Pods("control").Delete(context.Background(), pod.Name, metav1.DeleteOptions{}); err != nil {
				t.Fatal(err)
			}
			editRecord(t, p, func(r *state.Record) {
				r.Attempt.Worker = nil
				r.Attempt.Scratch = nil
				r.Attempt.State = "reserved"
				r.Cleanup.Worker = "not-created"
				r.Cleanup.Scratch = "not-created"
			})
			client := p.Client.(*fake.Clientset)
			client.PrependReactor("create", "persistentvolumeclaims", func(a ktesting.Action) (bool, runtime.Object, error) {
				a.(ktesting.CreateAction).GetObject().(*corev1.PersistentVolumeClaim).UID = "created-scratch-uid"
				return false, nil, nil
			})
			client.PrependReactor("create", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
				created := a.(ktesting.CreateAction).GetObject().(*corev1.Pod)
				created.UID = "created-worker-uid"
				created.Status.Phase = corev1.PodFailed
				created.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "fixture", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 143}}}}
				return false, nil, nil
			})
			failWrite := true
			client.PrependReactor("update", "configmaps", func(a ktesting.Action) (bool, runtime.Object, error) {
				cm := a.(ktesting.UpdateAction).GetObject().(*corev1.ConfigMap)
				r, err := state.Decode([]byte(cm.Data["request.json"]))
				if err != nil {
					t.Fatal(err)
				}
				hit := window == "scratch" && r.Attempt.Scratch != nil || window == "worker" && r.Attempt.Worker != nil
				if failWrite && hit {
					return true, nil, state.ErrRecovery
				}
				return false, nil, nil
			})
			if err := p.Populate(context.Background(), params); err == nil {
				t.Fatal("injected record write did not block")
			}
			_, before, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			if window == "scratch" && before.Attempt.Scratch != nil || window == "worker" && before.Attempt.Worker != nil {
				t.Fatal("failed write unexpectedly recorded identity")
			}
			if err := p.Client.CoreV1().PersistentVolumeClaims("tenant").Delete(context.Background(), "claim", metav1.DeleteOptions{}); err != nil {
				t.Fatal(err)
			}
			failWrite = false
			for i := 0; i < 5; i++ {
				p.observeOnce(context.Background())
			}
			_, after, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			if after.Attempt.Scratch == nil || after.Attempt.Scratch.UID != "created-scratch-uid" || after.Cleanup.Scratch != "complete" || after.Cleanup.Worker != "complete" || after.Cycle.AttemptsStarted != 1 {
				t.Fatalf("unrecovered create window: %+v", after)
			}
			if window == "worker" && (after.Attempt.Worker == nil || after.Attempt.Worker.UID != "created-worker-uid") {
				t.Fatal("writer create identity lost")
			}
		})
	}
}

func TestObserverTransientRecordReadDoesNotFailSuccessfulRequest(t *testing.T) {
	for name, readErr := range map[string]error{
		"unauthorized": apierrors.NewUnauthorized("revoked pod identity"),
		"forbidden":    apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "record", nil),
		"timeout":      apierrors.NewTimeoutError("temporary API failure", 1),
		"not-found":    apierrors.NewNotFound(schema.GroupResource{Resource: "configmaps"}, "record"),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			p, params, pod := fixtureProvider(t)
			terminate(t, p, pod, success, 0)
			if done, err := p.Complete(ctx, params); err != nil || !done {
				t.Fatalf("completion: %t %v", done, err)
			}
			cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			cm.Annotations = map[string]string{state.Prefix + "request-namespace": "tenant", state.Prefix + "request-name": "claim"}
			if _, err = p.Client.CoreV1().ConfigMaps("control").Update(ctx, cm, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			claim, err := p.Client.CoreV1().PersistentVolumeClaims("tenant").Get(ctx, "claim", metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			claim.Status.Phase = corev1.ClaimBound
			claim.Spec.VolumeName = "pv"
			claim.Annotations[state.Prefix+"phase"] = "pending" // Tampered while uninstalled.
			if _, err = p.Client.CoreV1().PersistentVolumeClaims("tenant").Update(ctx, claim, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			pv, err := p.Client.CoreV1().PersistentVolumes().Get(ctx, "pv", metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			pv.Spec.ClaimRef = &corev1.ObjectReference{Name: "claim", Namespace: "tenant", UID: "claim-uid"}
			if _, err = p.Client.CoreV1().PersistentVolumes().Update(ctx, pv, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			blocked := true
			client := p.Client.(*fake.Clientset)
			client.PrependReactor("get", "configmaps", func(ktesting.Action) (bool, runtime.Object, error) {
				if blocked {
					return true, nil, readErr
				}
				return false, nil, nil
			})
			client.ClearActions()
			p.observeOnce(ctx)
			for _, a := range client.Actions() {
				if a.GetVerb() == "update" || a.GetVerb() == "patch" || a.GetVerb() == "create" || a.GetVerb() == "delete" {
					t.Fatalf("API read failure authorized mutation: %s %s", a.GetVerb(), a.GetResource().Resource)
				}
			}
			blocked = false
			p.observeOnce(ctx)
			claim, err = p.Client.CoreV1().PersistentVolumeClaims("tenant").Get(ctx, "claim", metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if claim.Annotations[state.Prefix+"phase"] != "succeeded" {
				t.Fatalf("success not restored: %v", claim.Annotations)
			}
			afterCM, after, err := p.Store.Load(ctx, r.Request)
			if err != nil {
				t.Fatal(err)
			}
			if afterCM.UID != cm.UID || after.Cycle.AttemptsStarted != 1 || after.Result == nil || after.Attempt.Worker.UID != string(pod.UID) {
				t.Fatal("reinstall changed durable identity/result/budget")
			}
			noPodCreates(t, p)
		})
	}
}
