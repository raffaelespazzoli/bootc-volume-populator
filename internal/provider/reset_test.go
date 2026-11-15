package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	discoveryfake "k8s.io/client-go/discovery/fake"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestResetRequiresExactTerminationAndDeletion(t *testing.T) {
	for _, bad := range []string{"", "stale", "missing", "nonzero", "stale-result", "unknown-field"} {
		t.Run(bad, func(t *testing.T) {
			ctx := context.Background()
			p, params, pod := fixtureProvider(t)
			now := time.Now().UTC()
			p.Now = func() time.Time { return now }
			cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			r.Retry = &state.Retry{Version: 1, ResetImage: "registry.test/reset@sha256:" + strings.Repeat("a", 64), ServiceAccount: "worker"}
			r.Cycle.RetryLimit = 3
			r.FailAt("WorkerInterrupted", now)
			r.Attempt.WritersStoppedAt = now.Format(time.RFC3339)
			r.Cleanup.Worker = "complete"
			r.Cleanup.Scratch = "complete"
			_ = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{})
			bytes, _ := json.Marshal(r)
			cm.Data["request.json"] = string(bytes)
			_, _ = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{})
			cm, r, _ = p.Store.Load(ctx, r.Request)
			now = now.Add(30 * time.Second)
			if e := r.Advance(now, nil, 3); e != nil {
				t.Fatal(e)
			}
			r.Attempt.Invocation = &state.Invocation{Image: p.WorkerImage, ServiceAccount: "worker", StorageClass: p.StorageClass}
			if _, e := p.Store.Save(ctx, cm, r); e != nil {
				t.Fatal(e)
			}
			p.Client.(*fake.Clientset).PrependReactor("create", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
				obj := a.(ktesting.CreateAction).GetObject().(*corev1.Pod)
				obj.UID = types.UID("reset-uid")
				return false, nil, nil
			})
			cm, r, _ = p.Store.Load(ctx, r.Request)
			ready, e := p.resetOutput(ctx, cm, r, params.Pvc, params.PvcPrime)
			if ready || e != nil {
				t.Fatalf("create: %v %v", ready, e)
			}
			cm, r, _ = p.Store.Load(ctx, r.Request)
			z := r.Retry.Reset
			resetPod, e := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, z.Pod.Name, metav1.GetOptions{})
			if e != nil {
				t.Fatal(e)
			}
			if bad == "missing" {
				_ = p.Client.CoreV1().Pods(resetPod.Namespace).Delete(ctx, resetPod.Name, metav1.DeleteOptions{})
			} else {
				if bad == "stale" {
					resetPod.UID = "wrong"
				}
				result, _ := json.Marshal(map[string]any{"version": 1, "invocation": z.InvocationID})
				if bad == "stale-result" {
					result = []byte(`{"version":1,"invocation":"stale"}`)
				}
				if bad == "unknown-field" {
					result = []byte(`{"version":1,"invocation":"` + z.InvocationID + `","extra":true}`)
				}
				code := int32(0)
				if bad == "nonzero" {
					code = 1
				}
				resetPod.Status.Phase = corev1.PodSucceeded
				resetPod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "reset", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Message: string(result)}}}}
				_, _ = p.Client.CoreV1().Pods(resetPod.Namespace).Update(ctx, resetPod, metav1.UpdateOptions{})
			}
			ready, e = p.resetOutput(ctx, cm, r, params.Pvc, params.PvcPrime)
			if bad != "" {
				_, stored, loadErr := p.Store.Load(ctx, r.Request)
				if loadErr != nil || stored.Reason != "StateRecoveryRequired" || !stored.Retry.Reset.RecoveryRequired || stored.Retry.Reset.Pod.UID != "reset-uid" {
					t.Fatal("recovery diagnosis or retained UID lost")
				}
				claim, _ := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
				if claim.Annotations[state.Prefix+"reason"] != "StateRecoveryRequired" {
					t.Fatal("recovery not projected")
				}
				if ready || e == nil {
					t.Fatal("unsafe reset authorized")
				}
				return
			}
			if ready || e == nil {
				t.Fatal("deletion must be observed")
			}
			cm, r, _ = p.Store.Load(ctx, r.Request)
			ready, e = p.resetOutput(ctx, cm, r, params.Pvc, params.PvcPrime)
			if !ready || e != nil {
				t.Fatalf("completed reset: %v %v", ready, e)
			}
			_, r, _ = p.Store.Load(ctx, r.Request)
			if !r.Retry.Reset.Removed || r.Retry.Reset.CompletedAt == "" || r.Attempt.Sequence != 2 || r.Attempt.Worker != nil {
				t.Fatal("lost reset evidence")
			}
			desired := worker.ResetPod(r)
			if len(desired.Spec.Volumes) != 1 || desired.Spec.Volumes[0].PersistentVolumeClaim.ClaimName != r.Prime.Name || *desired.Spec.AutomountServiceAccountToken {
				t.Fatal("reset exposure")
			}
		})
	}
}

func TestResetRefusesOtherActiveOutputUsers(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	_, r, _ := p.Store.Load(context.Background(), identity(params.Pvc))
	if p.resetExclusive(context.Background(), r, nil) == nil {
		t.Fatal("active writer ignored")
	}
	pods, _ := p.Client.CoreV1().Pods(r.Prime.Namespace).List(context.Background(), metav1.ListOptions{})
	for _, pod := range pods.Items {
		pod.Status.Phase = corev1.PodSucceeded
		_, _ = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(context.Background(), &pod, metav1.UpdateOptions{})
	}
	if e := p.resetExclusive(context.Background(), r, nil); e != nil {
		t.Fatal(e)
	}
}

func TestPopulateWaitsForResetCessationAndRemovalAndPreservesVerifiedOutput(t *testing.T) {
	ctx := context.Background()
	p, params, oldWorker := fixtureProvider(t)
	now := time.Now().UTC()
	p.Now = func() time.Time { return now }
	cm, r, e := p.Store.Load(ctx, identity(params.Pvc))
	if e != nil {
		t.Fatal(e)
	}
	acceptedInput := *r.Input
	r.Retry = &state.Retry{Version: 1, ResetImage: "registry.test/reset@sha256:" + strings.Repeat("a", 64), ServiceAccount: "worker"}
	r.Cycle.RetryLimit = 3
	r.FailAt("WorkerInterrupted", now)
	r.Attempt.WritersStoppedAt = now.Format(time.RFC3339)
	r.Cleanup.Worker = "complete"
	r.Cleanup.Scratch = "complete"
	if e = p.Client.CoreV1().Pods(oldWorker.Namespace).Delete(ctx, oldWorker.Name, metav1.DeleteOptions{}); e != nil {
		t.Fatal(e)
	}
	// Establish the preceding ceased attempt as the fixture's initial trusted state.
	data, _ := json.Marshal(r)
	cm.Data["request.json"] = string(data)
	if _, e = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{}); e != nil {
		t.Fatal(e)
	}
	cm, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	now = now.Add(30 * time.Second)
	if e = r.Advance(now, nil, 3); e != nil {
		t.Fatal(e)
	}
	r.Attempt.Invocation = &state.Invocation{Image: p.WorkerImage, ServiceAccount: "worker", StorageClass: p.StorageClass}
	if _, e = p.Store.Save(ctx, cm, r); e != nil {
		t.Fatal(e)
	}
	cm, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	// Preflight is already accepted; this test exercises Populate's resource ordering.
	r.Input = &acceptedInput
	if _, e = p.Store.Save(ctx, cm, r); e != nil {
		t.Fatal(e)
	}
	client := p.Client.(*fake.Clientset)
	resetCreates, workerCreates := 0, 0
	holdResetDeletion := true
	client.PrependReactor("create", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		pod := a.(ktesting.CreateAction).GetObject().(*corev1.Pod)
		if pod.Labels[state.Prefix+"component"] == "reset" {
			resetCreates++
			pod.UID = "reset-uid"
		} else {
			workerCreates++
			pod.UID = "fresh-worker-uid"
		}
		return false, nil, nil
	})
	client.PrependReactor("create", "persistentvolumeclaims", func(a ktesting.Action) (bool, runtime.Object, error) {
		a.(ktesting.CreateAction).GetObject().(*corev1.PersistentVolumeClaim).UID = "fresh-scratch-uid"
		return false, nil, nil
	})
	client.PrependReactor("delete", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		if holdResetDeletion && strings.HasPrefix(a.(ktesting.DeleteAction).GetName(), "reset-") {
			return true, nil, nil
		}
		return false, nil, nil
	})
	assertBlocked := func() {
		t.Helper()
		if err := p.Populate(ctx, params); err == nil {
			t.Fatal("Populate completed while reset still active/retained")
		}
		_, latest, err := p.Store.Load(ctx, r.Request)
		if err != nil {
			t.Fatal(err)
		}
		if latest.Attempt.Worker != nil || latest.Attempt.Scratch != nil || workerCreates != 0 {
			t.Fatal("fresh conversion created before reset deletion")
		}
	}
	assertBlocked()
	_, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	resetPod, e := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, r.Retry.Reset.Pod.Name, metav1.GetOptions{})
	if e != nil {
		t.Fatal(e)
	}
	message, _ := json.Marshal(map[string]any{"version": 1, "invocation": r.Retry.Reset.InvocationID})
	resetPod.Status.Phase = corev1.PodRunning
	resetPod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "reset", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, Message: string(message)}}}}
	if _, e = p.Client.CoreV1().Pods(resetPod.Namespace).UpdateStatus(ctx, resetPod, metav1.UpdateOptions{}); e != nil {
		t.Fatal(e)
	}
	assertBlocked() // A container result alone does not prove aggregate Pod cessation.
	resetPod.Status.Phase = corev1.PodSucceeded
	if _, e = p.Client.CoreV1().Pods(resetPod.Namespace).UpdateStatus(ctx, resetPod, metav1.UpdateOptions{}); e != nil {
		t.Fatal(e)
	}
	assertBlocked() // Successful cessation is persisted, but deletion is still pending.
	assertBlocked() // Repeated Populate cannot bypass the retained reset Pod.
	holdResetDeletion = false
	assertBlocked() // Delete request succeeds; absence must be observed on the next callback.
	if e = p.Populate(ctx, params); e != nil {
		t.Fatal(e)
	}
	_, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	if resetCreates != 1 || workerCreates != 1 || r.Attempt.Worker == nil || r.Attempt.Worker.UID == string(oldWorker.UID) || !r.Retry.Reset.Removed || r.Retry.Reset.CompletedAt == "" {
		t.Fatal("missing exclusive fresh-conversion transition")
	}
	fresh, e := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
	if e != nil {
		t.Fatal(e)
	}
	terminate(t, p, fresh, success, 0)
	if done, err := p.Complete(ctx, params); err != nil || !done {
		t.Fatalf("verification failed: %v %v", done, err)
	}
	_, verified, e := p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	evidence, _ := json.Marshal(verified.Result)
	if e = p.Populate(ctx, params); e != nil {
		t.Fatal(e)
	} // Verified, not yet handed off.
	claim, e := p.Client.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Get(ctx, params.Pvc.Name, metav1.GetOptions{})
	if e != nil {
		t.Fatal(e)
	}
	claim.Spec.VolumeName = "pv"
	claim.Status.Phase = corev1.ClaimBound
	if _, e = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(ctx, claim, metav1.UpdateOptions{}); e != nil {
		t.Fatal(e)
	}
	if p.Populate(ctx, params) == nil {
		t.Fatal("bound claim admitted for population")
	}
	_, after, e := p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	afterEvidence, _ := json.Marshal(after.Result)
	if string(evidence) != string(afterEvidence) || resetCreates != 1 || workerCreates != 1 {
		t.Fatal("verified/bound output was reset or rebuilt")
	}
}

func pendingResetFixture(t *testing.T) (*Provider, machinery.PopulatorParams, state.Record) {
	t.Helper()
	ctx := context.Background()
	p, params, pod := fixtureProvider(t)
	now := time.Now().UTC()
	cm, r, e := p.Store.Load(ctx, identity(params.Pvc))
	if e != nil {
		t.Fatal(e)
	}
	input := *r.Input
	r.Retry = &state.Retry{Version: 1, ResetImage: "registry.test/reset@sha256:" + strings.Repeat("a", 64), ServiceAccount: "worker"}
	r.Cycle.RetryLimit = 3
	r.FailAt("WorkerInterrupted", now)
	r.Attempt.WritersStoppedAt = now.Format(time.RFC3339Nano)
	r.Cleanup.Worker = "complete"
	r.Cleanup.Scratch = "complete"
	if e = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{}); e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(r)
	cm.Data["request.json"] = string(data)
	if _, e = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{}); e != nil {
		t.Fatal(e)
	}
	cm, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.Advance(now.Add(30*time.Second), nil, 3); e != nil {
		t.Fatal(e)
	}
	r.Attempt.Invocation = &state.Invocation{Image: p.WorkerImage, ServiceAccount: "worker", StorageClass: p.StorageClass}
	if _, e = p.Store.Save(ctx, cm, r); e != nil {
		t.Fatal(e)
	}
	cm, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	r.Input = &input
	if _, e = p.Store.Save(ctx, cm, r); e != nil {
		t.Fatal(e)
	}
	p.Client.(*fake.Clientset).PrependReactor("create", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		a.(ktesting.CreateAction).GetObject().(*corev1.Pod).UID = "reset-uid"
		return false, nil, nil
	})
	return p, params, r
}

func TestOriginalDeletionWaitsForRunningAndCompletedResetCleanup(t *testing.T) {
	for _, completed := range []bool{false, true} {
		t.Run(fmt.Sprint("completed=", completed), func(t *testing.T) {
			ctx := context.Background()
			p, params, r := pendingResetFixture(t)
			client := p.Client.(*fake.Clientset)
			hold := true
			client.PrependReactor("delete", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
				pod, e := client.Tracker().Get(corev1.SchemeGroupVersion.WithResource("pods"), a.GetNamespace(), a.(ktesting.DeleteAction).GetName())
				if e != nil {
					return false, nil, nil
				}
				if hold || hasWriterFinalizer(pod.(*corev1.Pod)) {
					return true, nil, nil
				}
				return false, nil, nil
			})
			cm, r, e := p.Store.Load(ctx, r.Request)
			if e != nil {
				t.Fatal(e)
			}
			if ready, e := p.resetOutput(ctx, cm, r, params.Pvc, params.PvcPrime); ready || e != nil {
				t.Fatalf("reset create %v %v", ready, e)
			}
			cm, r, e = p.Store.Load(ctx, r.Request)
			if e != nil {
				t.Fatal(e)
			}
			pod, e := client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, r.Retry.Reset.Pod.Name, metav1.GetOptions{})
			if e != nil {
				t.Fatal(e)
			}
			message, _ := json.Marshal(map[string]any{"version": 1, "invocation": r.Retry.Reset.InvocationID})
			if completed {
				pod.Status.Phase = corev1.PodSucceeded
				pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "reset", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: string(message)}}}}
				if _, e = client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); e != nil {
					t.Fatal(e)
				}
				if ready, e := p.resetOutput(ctx, cm, r, params.Pvc, params.PvcPrime); ready || e == nil {
					t.Fatal("reset deletion not awaited")
				}
				claim := params.Pvc.DeepCopy()
				stamp := metav1.Now()
				claim.DeletionTimestamp = &stamp
				claim.Finalizers = []string{"test/retained"}
				if _, e = client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(ctx, claim, metav1.UpdateOptions{}); e != nil {
					t.Fatal(e)
				}
			} else {
				pod.Status.Phase = corev1.PodRunning
				if _, e = client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); e != nil {
					t.Fatal(e)
				}
				if e = client.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Delete(ctx, params.Pvc.Name, metav1.DeleteOptions{}); e != nil {
					t.Fatal(e)
				}
			}
			if e = p.observeRequest(ctx, cm.Name); e == nil {
				t.Fatal("cleanup succeeded with retained reset")
			}
			_, r, e = p.Store.Load(ctx, r.Request)
			if e != nil {
				t.Fatal(e)
			}
			if !r.Retry.Reset.RecoveryRequired || r.Retry.Reset.Removed {
				t.Fatal("lost reset cleanup obligation")
			}
			if !completed {
				pod, e = client.CoreV1().Pods(pod.Namespace).Get(ctx, pod.Name, metav1.GetOptions{})
				if e != nil || !hasWriterFinalizer(pod) {
					t.Fatal("writer removed before cessation")
				}
				pod.Status.Phase = corev1.PodFailed
				pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "reset", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 143}}}}
				if _, e = client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); e != nil {
					t.Fatal(e)
				}
			}
			hold = false
			if e = p.observeRequest(ctx, cm.Name); e == nil {
				t.Fatal("cleanup skipped observed reset absence")
			}
			if e = p.observeRequest(ctx, cm.Name); e != nil {
				t.Fatal(e)
			}
			_, r, e = p.Store.Load(ctx, r.Request)
			if e != nil {
				t.Fatal(e)
			}
			if !r.Retry.Reset.Removed || r.Retry.Reset.StoppedAt == "" {
				t.Fatal("reset cessation/removal evidence missing")
			}
			// Even if called directly with a reserved-state candidate, removal after
			// abandonment must never be interpreted as successful reset authority.
			candidate := r
			copyAttempt := *r.Attempt
			candidate.Attempt = &copyAttempt
			candidate.Attempt.State = "reserved"
			freshCM, _, loadErr := p.Store.Load(ctx, r.Request)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if ready, _ := p.resetOutput(ctx, freshCM, candidate, params.Pvc, params.PvcPrime); ready {
				t.Fatal("removed abandoned reset authorized conversion")
			}
			if e = r.Advance(time.Now().Add(time.Hour), r.InputObservation, 3); e == nil {
				t.Fatal("abandoned reset reopened")
			}
			if _, e = client.CoreV1().PersistentVolumeClaims(params.PvcPrime.Namespace).Get(ctx, params.PvcPrime.Name, metav1.GetOptions{}); e != nil {
				t.Fatal("prime removed")
			}
			if _, e = client.CoreV1().PersistentVolumes().Get(ctx, "pv", metav1.GetOptions{}); e != nil {
				t.Fatal("PV removed")
			}
		})
	}
}

func TestResetOutputRefusesActiveVMIWithoutActivePod(t *testing.T) {
	ctx := context.Background()
	p, params, r := pendingResetFixture(t)
	p.Client.Discovery().(*discoveryfake.FakeDiscovery).Resources = []*metav1.APIResourceList{{GroupVersion: "kubevirt.io/v1", APIResources: []metav1.APIResource{{Name: "virtualmachineinstances", Namespaced: true}}}}
	vmi := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance", "metadata": map[string]any{"name": "competing", "namespace": r.Prime.Namespace}, "status": map[string]any{"phase": "Running"}, "spec": map[string]any{"volumes": []any{map[string]any{"name": "output", "persistentVolumeClaim": map[string]any{"claimName": r.Prime.Name}}}}}}
	p.VMClient = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{worker.VMIResource: "VirtualMachineInstanceList"}, vmi)
	cm, r, e := p.Store.Load(ctx, r.Request)
	if e != nil {
		t.Fatal(e)
	}
	if ready, e := p.resetOutput(ctx, cm, r, params.Pvc, params.PvcPrime); ready || !errors.Is(e, state.ErrRecovery) {
		t.Fatalf("active VMI allowed: %v %v", ready, e)
	}
	pods, e := p.Client.CoreV1().Pods(r.Prime.Namespace).List(ctx, metav1.ListOptions{})
	if e != nil || len(pods.Items) != 0 {
		t.Fatal("reset created beside active VMI")
	}
}
