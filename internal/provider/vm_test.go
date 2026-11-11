package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
	storagev1 "k8s.io/api/storage/v1"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func vmProvider(t *testing.T) (*Provider, machinery.PopulatorParams, *corev1.Pod) {
	t.Helper()
	ctx := context.Background()
	p, params, old := fixtureProvider(t)
	_ = p.Client.CoreV1().Pods(old.Namespace).Delete(ctx, old.Name, metav1.DeleteOptions{})
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	r.SchemaVersion = 2
	r.Attempt.Invocation = nil
	r.Attempt.Worker = nil
	r.Attempt.State = "reserved"
	image := "quay.io/example/image@sha256:" + strings.Repeat("a", 64)
	r.Input.ResolvedDigest = image
	r.Attempt.VM = &state.VMRuntime{CreateRequestedAt: time.Now().UTC().Format(time.RFC3339), InvocationID: "12345678-1234-1234-1234-123456789abc", Invocation: state.VMInvocation{ApplianceImage: image, BuilderImage: image, VerifierImage: image, PayloadSHA256: worker.PayloadSHA256(), ServiceAccount: "worker", StorageClass: "ontap-san", ScratchBytes: 40 * 1024 * 1024 * 1024, OutputBytes: 20 * 1024 * 1024 * 1024, ArtifactBytes: 10 * 1024 * 1024 * 1024, DeadlineSeconds: 3600}}
	secret, err := worker.VMPayload(r)
	if err != nil {
		t.Fatal(err)
	}
	secret.UID = "payload-uid"
	sid := identity(secret)
	r.Attempt.VM.PayloadSecret = &sid
	_, _ = p.Client.CoreV1().Secrets(secret.Namespace).Create(ctx, secret, metav1.CreateOptions{})
	vm, err := worker.VM(r)
	if err != nil {
		t.Fatal(err)
	}
	vm.SetUID("vm-uid")
	id := identity(vm)
	r.Attempt.Worker = &id
	r.Attempt.State = "running"
	spec, _, _ := unstructured.NestedMap(vm.Object, "spec", "template", "spec")
	vmi := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance", "metadata": map[string]any{"name": vm.GetName(), "namespace": "control", "uid": "vmi-uid", "ownerReferences": []any{map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "name": vm.GetName(), "uid": "vm-uid"}}}, "spec": spec, "status": map[string]any{"phase": "Succeeded"}}}
	p.VMClient = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{worker.VMResource: "VirtualMachineList", worker.VMIResource: "VirtualMachineInstanceList"}, vm, vmi)
	uid := int64(107)
	yes, no := true, false
	launcher := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "launcher", Namespace: "control", UID: "launcher-uid", Labels: map[string]string{"kubevirt.io/created-by": "vmi-uid"}, Annotations: map[string]string{"openshift.io/scc": "kubevirt-controller"}, OwnerReferences: []metav1.OwnerReference{{UID: "vmi-uid"}}}, Spec: corev1.PodSpec{AutomountServiceAccountToken: &no, SecurityContext: &corev1.PodSecurityContext{RunAsUser: &uid, RunAsGroup: &uid, FSGroup: &uid, RunAsNonRoot: &yes}, Containers: []corev1.Container{{Name: "compute", SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: &no, Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}}}}, Status: corev1.PodStatus{Phase: corev1.PodSucceeded}}
	profile := "kubevirt/kubevirt.json"
	launcher.Spec.SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeLocalhost, LocalhostProfile: &profile}
	for _, name := range []string{"volumeroot", "guest-console-log", "container-disk-binary", "volumeroot-init"} {
		c := launcher.Spec.Containers[0].DeepCopy()
		c.Name = name
		launcher.Spec.Containers = append(launcher.Spec.Containers, *c)
	}
	_, _ = p.Client.CoreV1().Pods("control").Create(ctx, launcher, metav1.CreateOptions{})
	verifier := worker.Verifier(r)
	verifier.Annotations["openshift.io/scc"] = "restricted-v2"
	nonroot := int64(1001350000)
	verifier.Spec.Containers[0].SecurityContext.RunAsUser = &nonroot
	verifier.UID = "verifier-uid"
	v := r.Attempt.VM
	msg, _ := json.Marshal(protocol.VMResult{SchemaVersion: 2, InvocationID: v.InvocationID, RequestUID: r.Request.UID, AttemptSequence: 1, SourceDigest: r.Input.ResolvedDigest, PayloadSHA256: v.Invocation.PayloadSHA256, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: v.Invocation.ArtifactBytes, SHA256: strings.Repeat("c", 64)})
	verifier.Status.Phase = corev1.PodSucceeded
	verifier.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "verifier", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: string(msg), ExitCode: 0}}}}
	_, _ = p.Client.CoreV1().Pods("control").Create(ctx, verifier, metav1.CreateOptions{})
	if err = r.Validate(); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(r)
	cm.Data["request.json"] = string(data)
	if _, err = p.Client.CoreV1().ConfigMaps("control").Update(ctx, cm, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	return p, params, verifier
}
func TestVMHandoffPersistsIndependentEvidence(t *testing.T) {
	p, params, _ := vmProvider(t)
	done, err := p.Complete(context.Background(), params)
	if err != nil || !done {
		t.Fatalf("completion %v %v", done, err)
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil || r.Result == nil || r.Result.VM == nil || r.Result.VM.Verifier.UID != "verifier-uid" || r.Result.VM.VMI.UID != "vmi-uid" || r.Phase == "succeeded" {
		t.Fatalf("lost evidence: %+v %v", r, err)
	}
}
func TestVMHandoffRejectsMissingWriterAndMismatch(t *testing.T) {
	for _, name := range []string{"nonzero-verifier", "wrong-invocation", "missing-vmi", "active-launcher", "record-write-fails", "wrong-pv-claim"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			p, params, v := vmProvider(t)
			switch name {
			case "nonzero-verifier":
				v.Status.ContainerStatuses[0].State.Terminated.ExitCode = 1
				_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, v, metav1.UpdateOptions{})
			case "wrong-invocation":
				v.Status.ContainerStatuses[0].State.Terminated.Message = strings.ReplaceAll(v.Status.ContainerStatuses[0].State.Terminated.Message, "12345678-1234-1234-1234-123456789abc", "12345678-1234-1234-1234-123456789abd")
				_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, v, metav1.UpdateOptions{})
			case "missing-vmi":
				editRecord(t, p, func(r *state.Record) {
					r.Attempt.VM.VMI = &state.Identity{Namespace: "control", Name: r.Attempt.Worker.Name, UID: "vmi-uid"}
				})
				list, _ := p.VMClient.Resource(worker.VMIResource).Namespace("control").List(ctx, metav1.ListOptions{})
				_ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Delete(ctx, list.Items[0].GetName(), metav1.DeleteOptions{})
			case "active-launcher":
				pod, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
				pod.Status.Phase = corev1.PodRunning
				_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, pod, metav1.UpdateOptions{})
			case "record-write-fails":
				p.Client.(*fake.Clientset).PrependReactor("update", "configmaps", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, state.ErrRecovery })
			case "wrong-pv-claim":
				pv, _ := p.Client.CoreV1().PersistentVolumes().Get(ctx, "pv", metav1.GetOptions{})
				pv.Spec.ClaimRef.UID = "other"
				_, _ = p.Client.CoreV1().PersistentVolumes().Update(ctx, pv, metav1.UpdateOptions{})
			}
			if done, _ := p.Complete(ctx, params); done {
				t.Fatal("unsafe handoff")
			}
		})
	}
}

func TestVMStopIntentPrecedesMutationAndCessationPrecedesCleanup(t *testing.T) {
	ctx := context.Background()
	p, params, verifier := vmProvider(t)
	_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
	cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	r.Fail("ConversionFailed")
	if _, err := p.Store.Save(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	vmName := r.Attempt.Worker.Name
	vmi, _ := p.VMClient.Resource(worker.VMIResource).Namespace("control").Get(ctx, vmName, metav1.GetOptions{})
	_ = unstructured.SetNestedField(vmi.Object, "Running", "status", "phase")
	_, _ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Update(ctx, vmi, metav1.UpdateOptions{})
	pod, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	pod.Status.Phase = corev1.PodRunning
	_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, pod, metav1.UpdateOptions{})
	if err := p.Cleanup(ctx, params); err == nil {
		t.Fatal("active writer reported clean")
	}
	_, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil || r.Attempt.VM.StopRequestedAt == "" || r.Attempt.VM.WritersStoppedAt != "" {
		t.Fatalf("stop intent/cessation: %+v %v", r.Attempt.VM, err)
	}
	vm, _ := p.VMClient.Resource(worker.VMResource).Namespace("control").Get(ctx, vmName, metav1.GetOptions{})
	strategy, _, _ := unstructured.NestedString(vm.Object, "spec", "runStrategy")
	if strategy != "Halted" {
		t.Fatal("writer not stopped")
	}
	// Missing VMI alone never establishes cessation while launcher remains running.
	_ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Delete(ctx, vmName, metav1.DeleteOptions{})
	_ = unstructured.SetNestedField(vm.Object, "Stopped", "status", "printableStatus")
	_ = unstructured.SetNestedField(vm.Object, int64(0), "status", "observedGeneration")
	_, _ = p.VMClient.Resource(worker.VMResource).Namespace("control").Update(ctx, vm, metav1.UpdateOptions{})
	if err := p.Cleanup(ctx, params); err == nil {
		t.Fatal("disappearance alone accepted")
	}
	_, r, _ = p.Store.Load(ctx, identity(params.Pvc))
	if r.Attempt.VM.WritersStoppedAt != "" {
		t.Fatal("active launcher ignored")
	}
	pod.Status.Phase = corev1.PodFailed
	_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, pod, metav1.UpdateOptions{})
	_ = p.Cleanup(ctx, params)
	_, r, err = p.Store.Load(ctx, identity(params.Pvc))
	if err != nil || r.Attempt.VM.WritersStoppedAt == "" {
		t.Fatalf("positive ceased-writer chain not retained: %v", err)
	}
}

func TestVMStopRecordWriteFailurePreventsLifecycleMutation(t *testing.T) {
	ctx := context.Background()
	p, params, verifier := vmProvider(t)
	_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
	pods, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	pods.Status.Phase = corev1.PodRunning
	_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, pods, metav1.UpdateOptions{})
	p.Client.(*fake.Clientset).PrependReactor("update", "configmaps", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, state.ErrRecovery })
	_ = p.Cleanup(ctx, params)
	list, _ := p.VMClient.Resource(worker.VMResource).Namespace("control").List(ctx, metav1.ListOptions{})
	strategy, _, _ := unstructured.NestedString(list.Items[0].Object, "spec", "runStrategy")
	if strategy != "Once" {
		t.Fatal("VM mutated before durable stop intent")
	}
}

func TestVMAmbiguousCreateNeverRecreatesMissingWriter(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing-after-intent", true: "adopt-existing-after-intent"}[existing], func(t *testing.T) {
			ctx := context.Background()
			p, params, _ := vmProvider(t)
			cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			name := r.Attempt.Worker.Name
			r.Attempt.Worker = nil
			r.Attempt.State = "reserved"
			r.Attempt.VM.CreateRequestedAt = "2026-11-09T12:00:00Z"
			// Seed the durable state left by a lost create response. The VMI and
			// launcher remain even in the deleted-VM case.
			data, _ := json.Marshal(r)
			cm.Data["request.json"] = string(data)
			cm, err = p.Client.CoreV1().ConfigMaps("control").Update(ctx, cm, metav1.UpdateOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if !existing {
				if err = p.VMClient.Resource(worker.VMResource).Namespace("control").Delete(ctx, name, metav1.DeleteOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			creates := 0
			p.VMClient.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "virtualmachines", func(ktesting.Action) (bool, runtime.Object, error) {
				creates++
				return false, nil, nil
			})
			for n := 0; n < 2; n++ {
				err = p.ensureVM(ctx, cm, r)
				if existing && err != nil || !existing && err != state.ErrRecovery {
					t.Fatalf("existing=%v: %v", existing, err)
				}
				cm, r, err = p.Store.Load(ctx, identity(params.Pvc))
				if err != nil {
					t.Fatal(err)
				}
			}
			if creates != 0 {
				t.Fatal("reissued an ambiguous VM create")
			}
			if existing && (r.Attempt.Worker == nil || r.Attempt.Worker.UID != "vm-uid") || !existing && r.Attempt.Worker != nil {
				t.Fatal("incorrect ambiguous-create adoption")
			}
		})
	}
}

func TestDynamicCompletionRecordRetainsPlanAndBounds(t *testing.T) {
	p, params, _ := vmProvider(t)
	if done, err := p.Complete(context.Background(), params); !done || err != nil {
		t.Fatal(done, err)
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	// Construct a completed dynamic record to exercise persisted recovery validation.
	i := &r.Attempt.VM.Invocation
	i.ApplianceImage = storage.MeasuredAppliance
	i.BuilderImage = storage.MeasuredBuilder
	i.ArtifactBytes = 0
	i.OutputBytes = 30 << 30
	i.Storage = &storage.Admission{Version: 2, Profile: &storage.Profile{SizingVersion: 2, ScratchClassUID: "scratch-class", BuilderImage: storage.MeasuredBuilder, OutputMode: corev1.PersistentVolumeBlock, OutputClass: "ontap-san", OutputClassUID: "output-class", BindingMode: storagev1.VolumeBindingImmediate, ScratchClass: "ontap-san", OutputBytes: 30 << 30, ScratchBytes: 40 << 30}}
	r.Result.VM.Bytes = 12 << 30
	r.Result.VM.PlannedBytes = 12 << 30
	r.Result.VM.OutputBytes = 32 << 30
	for _, kind := range []string{"valid", "unknown-plan", "undersized-request", "undersized-device", "changed-produced-bytes"} {
		data, _ := json.Marshal(r)
		copy, err := state.Decode(data)
		if err != nil {
			t.Fatal("valid dynamic record", err)
		}
		switch kind {
		case "unknown-plan":
			copy.Result.VM.PlannedBytes = 0
		case "undersized-request":
			copy.Result.VM.Bytes = 31 << 30
			copy.Result.VM.PlannedBytes = 31 << 30
		case "undersized-device":
			copy.Result.VM.OutputBytes = 8 << 30
		case "changed-produced-bytes":
			copy.Result.VM.Bytes = 10 << 30
		}
		data, _ = json.Marshal(copy)
		_, err = state.Decode(data)
		if (err == nil) != (kind == "valid") {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	// Failed planning evidence survives recovery and projects exact bounded bytes.
	r.Result = nil
	r.Fail("InsufficientCapacity")
	e := r.VMExpectation()
	r.Attempt.VM.CapacityResult = &protocol.VMResult{SchemaVersion: 3, InvocationID: e.InvocationID, RequestUID: e.RequestUID, AttemptSequence: e.AttemptSequence, SourceDigest: e.SourceDigest, PayloadSHA256: e.PayloadSHA256, ConverterExitCode: 1, Outcome: "failed", Stage: "converting", Category: "InsufficientCapacity", PlannedBytes: 12 << 30, OutputBytes: 8 << 30}
	data, _ := json.Marshal(r)
	r, err = state.Decode(data)
	if err != nil {
		t.Fatal("failed sizing recovery", err)
	}
	if err = p.project(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(context.Background(), r.Request.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if claim.Annotations[state.Prefix+"capacity-required-bytes"] != "12884901888" || claim.Annotations[state.Prefix+"capacity-available-bytes"] != "8589934592" || !strings.Contains(populationMessage(r), "requiredBytes=12884901888 availableBytes=8589934592") {
		t.Fatal("capacity diagnostics lost")
	}
	if r.Result != nil {
		t.Fatal("failure authorized completion")
	}
	r.Attempt.VM.CapacityResult.PlannedBytes = 0
	data, _ = json.Marshal(r)
	if _, err = state.Decode(data); err == nil {
		t.Fatal("unknown failure sizing accepted")
	}

}
