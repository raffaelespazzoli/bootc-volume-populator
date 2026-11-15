package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestVMRetryCallbacksRequireCleanupAndSamePrimeReset(t *testing.T) {
	ctx := context.Background()
	p, params, verifier := vmProvider(t)
	now := time.Now().UTC()
	p.Now = func() time.Time { return now }
	p.RetryLimit = 3
	cm, initial, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	initial.Retry = &state.Retry{Version: 1, ResetImage: "registry.test/reset@sha256:" + strings.Repeat("a", 64), ServiceAccount: "worker"}
	initial.Cycle.RetryLimit = 3
	p.VMConfig = &initial.Attempt.VM.Invocation
	// Install the extension as initial fixture state; subsequent transitions use Store.Save.
	data, _ := json.Marshal(initial)
	cm.Data["request.json"] = string(data)
	if _, err = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	client := p.Client.(*fake.Clientset)
	// vmProvider predates Populate coverage and has no VM-shaped scratch.
	scratch := p.scratch(initial)
	scratch.UID = types.UID(initial.Attempt.Scratch.UID)
	_ = client.CoreV1().PersistentVolumeClaims(scratch.Namespace).Delete(ctx, scratch.Name, metav1.DeleteOptions{})
	if _, err = client.CoreV1().PersistentVolumeClaims(scratch.Namespace).Create(ctx, scratch, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	client.PrependReactor("create", "persistentvolumeclaims", func(a ktesting.Action) (bool, runtime.Object, error) {
		o := a.(ktesting.CreateAction).GetObject().(*corev1.PersistentVolumeClaim)
		o.UID = types.UID("scratch-uid")
		if o.Name != initial.Attempt.Scratch.Name {
			o.UID = "fresh-scratch-uid"
		}
		return false, nil, nil
	})
	client.PrependReactor("create", "secrets", func(a ktesting.Action) (bool, runtime.Object, error) {
		a.(ktesting.CreateAction).GetObject().(*corev1.Secret).UID = "fresh-payload-uid"
		return false, nil, nil
	})
	resetCreates, vmCreates := 0, 0
	client.PrependReactor("create", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		o := a.(ktesting.CreateAction).GetObject().(*corev1.Pod)
		if o.Labels[state.Prefix+"component"] == "reset" {
			resetCreates++
			o.UID = "reset-uid"
			o.Annotations["openshift.io/scc"] = "restricted-v2"
			uid := int64(1001350000)
			o.Spec.Containers[0].SecurityContext.RunAsUser = &uid
		}
		return false, nil, nil
	})
	p.VMClient.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "virtualmachines", func(a ktesting.Action) (bool, runtime.Object, error) {
		vmCreates++
		a.(ktesting.CreateAction).GetObject().(*unstructured.Unstructured).SetUID("fresh-vm-uid")
		return false, nil, nil
	})
	// A valid guest failure is observed only after the exact writer chain has ceased.
	var result protocol.VMResult
	if err = json.Unmarshal([]byte(verifier.Status.ContainerStatuses[0].State.Terminated.Message), &result); err != nil {
		t.Fatal(err)
	}
	result.Outcome = "failed"
	result.Category = "RegistryUnavailable"
	result.Bytes = 0
	result.SHA256 = ""
	result.ConverterExitCode = 1
	data, _ = json.Marshal(result)
	verifier.Status.Phase = corev1.PodFailed
	verifier.Status.ContainerStatuses[0].State.Terminated.Message = string(data)
	verifier.Status.ContainerStatuses[0].State.Terminated.ExitCode = 1
	if _, err = p.Client.CoreV1().Pods(verifier.Namespace).UpdateStatus(ctx, verifier, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err = p.Populate(ctx, params); err != nil {
		t.Fatal(err)
	}
	// Even a terminal verifier result cannot bypass an active launcher.
	launcher, err := client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	launcher.Status.Phase = corev1.PodRunning
	if _, err = client.CoreV1().Pods("control").UpdateStatus(ctx, launcher, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if done, e := p.Complete(ctx, params); done || e != nil {
		t.Fatalf("active launcher callback: done=%v err=%v", done, e)
	}
	_, active, err := p.Store.Load(ctx, initial.Request)
	if err != nil || active.Failure != nil || active.Attempt.VM.WritersStoppedAt != "" {
		t.Fatal("active launcher accepted as ceased")
	}
	launcher.Status.Phase = corev1.PodFailed
	if _, err = client.CoreV1().Pods("control").UpdateStatus(ctx, launcher, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if done, e := p.Complete(ctx, params); done || e == nil {
		t.Fatalf("failure callback: done=%v err=%v", done, e)
	}
	load := func() state.Record {
		t.Helper()
		_, r, e := p.Store.Load(ctx, initial.Request)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	failed := load()
	if failed.Failure == nil || failed.Failure.Reason != "RegistryUnavailable" || failed.Attempt.VM.WritersStoppedAt == "" || failed.Attempt.VM.VMI.UID != "vmi-uid" || len(failed.Attempt.VM.Launchers) != 1 || failed.Attempt.VM.Launchers[0].UID != "launcher-uid" || failed.Attempt.VM.Verifier.UID != string(verifier.UID) {
		t.Fatalf("missing failure/cessation chain: %+v", failed)
	}
	now = now.Add(30 * time.Second)
	// A retained terminal VMI still prevents cleanup/advancement, even past the deadline.
	for i := 0; i < 4; i++ {
		_ = p.Populate(ctx, params)
	}
	if r := load(); r.Attempt.Sequence != 1 || r.Cleanup.Scratch == "complete" || resetCreates != 0 || vmCreates != 0 {
		t.Fatal("advanced with retained VMI")
	}
	if err = p.VMClient.Resource(worker.VMIResource).Namespace("control").Delete(ctx, initial.Attempt.Worker.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8 && load().Attempt.Sequence == 1; i++ {
		_ = p.Populate(ctx, params)
	}
	advanced := load()
	if advanced.SchemaVersion != 2 || advanced.Attempt.Sequence != 2 || advanced.Retry.Previous == nil || advanced.Retry.Previous.Cleanup.Worker != "complete" || advanced.Retry.Previous.Cleanup.Scratch != "complete" {
		t.Fatalf("cleanup did not precede VM retry: %+v", advanced)
	}
	// Registry resolution is covered separately; seed accepted preflight for the
	// reserved attempt to isolate VM lifecycle/reset ordering from network fixtures.
	cm, advanced, err = p.Store.Load(ctx, initial.Request)
	if err != nil {
		t.Fatal(err)
	}
	advanced.Input = initial.Input
	if _, err = p.Store.Save(ctx, cm, advanced); err != nil {
		t.Fatal(err)
	}
	holdReset := true
	client.PrependReactor("delete", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		if holdReset && strings.HasPrefix(a.(ktesting.DeleteAction).GetName(), "reset-") {
			return true, nil, nil
		}
		return false, nil, nil
	})
	blocked := func() {
		t.Helper()
		if e := p.Populate(ctx, params); e == nil {
			t.Fatal("reset still present but Populate succeeded")
		}
		r := load()
		if r.Attempt.Worker != nil || r.Attempt.Scratch != nil || vmCreates != 0 {
			t.Fatal("VM resources created before reset absence")
		}
	}
	blocked()
	r := load()
	if r.Retry.Reset == nil || r.Retry.Reset.Pod == nil {
		t.Fatalf("reset not created: %+v", r)
	}
	pod, err := client.CoreV1().Pods("control").Get(ctx, r.Retry.Reset.Pod.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, _ = json.Marshal(map[string]any{"version": 1, "invocation": r.Retry.Reset.InvocationID})
	pod.Status.Phase = corev1.PodRunning
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "reset", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, Message: string(data)}}}}
	if _, err = client.CoreV1().Pods("control").UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	blocked()
	pod.Status.Phase = corev1.PodSucceeded
	if _, err = client.CoreV1().Pods("control").UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	blocked()
	blocked()
	holdReset = false
	blocked()
	if err = p.Populate(ctx, params); err != nil {
		t.Fatal(err)
	}
	fresh := load()
	if fresh.SchemaVersion != 2 || fresh.Attempt.Worker == nil || fresh.Attempt.Worker.UID != "fresh-vm-uid" || fresh.Attempt.Worker.Name == initial.Attempt.Worker.Name || fresh.Attempt.VM.InvocationID == initial.Attempt.VM.InvocationID || fresh.Prime.Identity != initial.Prime.Identity || resetCreates != 1 || vmCreates != 1 || !fresh.Retry.Reset.Removed || fresh.Retry.Reset.CompletedAt == "" {
		t.Fatalf("incorrect fresh VM transition: %+v", fresh)
	}
}
