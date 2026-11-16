package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestVMStopRetainsTerminalEvidenceAcrossRestart(t *testing.T) {
	ctx := context.Background()
	p, params, verifier := vmProvider(t)
	addScratch(t, p, params)
	_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
	cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	vmName := r.Attempt.Worker.Name
	vmi, _ := p.VMClient.Resource(worker.VMIResource).Namespace("control").Get(ctx, vmName, metav1.GetOptions{})
	_ = unstructured.SetNestedField(vmi.Object, "Running", "status", "phase")
	_, _ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Update(ctx, vmi, metav1.UpdateOptions{})
	pod, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	pod.Status.Phase = corev1.PodRunning
	pod.ResourceVersion = "observed-rv"
	pod.Finalizers = []string{"other.example/retain"}
	_, _ = p.Client.CoreV1().Pods("control").Update(ctx, pod, metav1.UpdateOptions{})
	p.VMClient.(*dynamicfake.FakeDynamicClient).PrependReactor("update", "virtualmachines", func(action ktesting.Action) (bool, runtime.Object, error) {
		retained, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
		if !hasWriterFinalizer(retained) {
			t.Fatal("VM stopped before launcher retention")
		}
		return false, nil, nil
	})
	if err := p.cleanupVM(ctx, cm, r); err == nil {
		t.Fatal("active writer reported clean")
	}
	// Simulate KubeVirt deleting the VMI and requesting launcher deletion. The
	// real API retains the terminal Pod because our finalizer is still present.
	_ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Delete(ctx, vmName, metav1.DeleteOptions{})
	vm, _ := p.VMClient.Resource(worker.VMResource).Namespace("control").Get(ctx, vmName, metav1.GetOptions{})
	_ = unstructured.SetNestedField(vm.Object, "Stopped", "status", "printableStatus")
	_ = unstructured.SetNestedField(vm.Object, vm.GetGeneration(), "status", "observedGeneration")
	_, _ = p.VMClient.Resource(worker.VMResource).Namespace("control").Update(ctx, vm, metav1.UpdateOptions{})
	pod, _ = p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	pod.Status.Phase = corev1.PodFailed
	now := metav1.Now()
	pod.DeletionTimestamp = &now
	_, _ = p.Client.CoreV1().Pods("control").Update(ctx, pod, metav1.UpdateOptions{})
	// A fresh provider must recover from API state alone. A failed durable save
	// must leave the terminal evidence and every dependency intact.
	restarted := &Provider{Client: p.Client, Store: p.Store, VMClient: p.VMClient}
	failSave := true
	cessationSaved := false
	p.Client.(*fake.Clientset).PrependReactor("update", "configmaps", func(action ktesting.Action) (bool, runtime.Object, error) {
		if failSave {
			return true, nil, errors.New("injected persistence failure")
		}
		saved, err := state.Decode([]byte(action.(ktesting.UpdateAction).GetObject().(*corev1.ConfigMap).Data["request.json"]))
		if err != nil {
			t.Fatal(err)
		}
		cessationSaved = saved.Attempt.VM.WritersStoppedAt != ""
		return false, nil, nil
	})
	cm, r, _ = p.Store.Load(ctx, identity(params.Pvc))
	if err := restarted.cleanupVM(ctx, cm, r); err == nil {
		t.Fatal("failed save ignored")
	}
	pod, _ = p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	if !hasWriterFinalizer(pod) {
		t.Fatal("evidence released before durable cessation")
	}
	_, r, _ = p.Store.Load(ctx, identity(params.Pvc))
	if r.Attempt.VM.WritersStoppedAt != "" {
		t.Fatal("failed save invented cessation")
	}
	if _, err := p.Client.CoreV1().PersistentVolumeClaims("control").Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{}); err != nil {
		t.Fatal("scratch removed before cessation")
	}
	failSave = false
	released := false
	p.Client.(*fake.Clientset).PrependReactor("update", "pods", func(action ktesting.Action) (bool, runtime.Object, error) {
		next := action.(ktesting.UpdateAction).GetObject().(*corev1.Pod)
		if next.Name == "launcher" && !hasWriterFinalizer(next) {
			if !cessationSaved {
				t.Fatal("release preceded cessation save")
			}
			if next.UID != pod.UID || next.ResourceVersion != pod.ResourceVersion || len(next.Finalizers) != 1 || next.Finalizers[0] != "other.example/retain" {
				t.Fatal("release changed identity or another finalizer")
			}
			released = true
		}
		return false, nil, nil
	})
	cm, r, _ = p.Store.Load(ctx, identity(params.Pvc))
	_ = restarted.cleanupVM(ctx, cm, r)
	if !released {
		t.Fatal("saved cessation did not release retained launcher")
	}
}

func TestVMStopRetentionRejectsAmbiguousLaunchers(t *testing.T) {
	for _, scenario := range []string{"replacement", "deleting", "missing", "update-error"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			p, params, _ := vmProvider(t)
			cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			// Persist identities while the VM/launcher are running, without cessation.
			vmi, _ := p.VMClient.Resource(worker.VMIResource).Namespace("control").Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
			_ = unstructured.SetNestedField(vmi.Object, "Running", "status", "phase")
			_, _ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Update(ctx, vmi, metav1.UpdateOptions{})
			pod, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
			pod.Status.Phase = corev1.PodRunning
			_, _ = p.Client.CoreV1().Pods("control").Update(ctx, pod, metav1.UpdateOptions{})
			cm, r, _, _ = p.observeVM(ctx, cm, r)
			switch scenario {
			case "replacement":
				pod.UID = "foreign"
			case "deleting":
				now := metav1.Now()
				pod.DeletionTimestamp = &now
			case "missing":
				_ = p.Client.CoreV1().Pods("control").Delete(ctx, pod.Name, metav1.DeleteOptions{})
			case "update-error":
				p.Client.(*fake.Clientset).PrependReactor("update", "pods", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("injected conflict") })
			}
			if scenario == "replacement" || scenario == "deleting" {
				_, _ = p.Client.CoreV1().Pods("control").Update(ctx, pod, metav1.UpdateOptions{})
			}
			if err := p.cleanupVM(ctx, cm, r); err == nil {
				t.Fatal("ambiguous launcher allowed cleanup")
			}
			vm, _ := p.VMClient.Resource(worker.VMResource).Namespace("control").Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
			strategy, _, _ := unstructured.NestedString(vm.Object, "spec", "runStrategy")
			if strategy != "Once" {
				t.Fatal("stop proceeded without retained evidence")
			}
			_, stored, _ := p.Store.Load(ctx, identity(params.Pvc))
			if stored.Attempt.VM.WritersStoppedAt != "" {
				t.Fatal("ambiguity fabricated cessation")
			}
			if scenario == "replacement" && !errors.Is(p.retainVMLauncher(ctx, stored), state.ErrRecovery) {
				t.Fatal("replacement not rejected")
			}
		})
	}
}

func TestVMPendingStopRediscoversAcrossRestart(t *testing.T) {
	for _, scenario := range []string{"early-abandonment", "launcher-list-error", "halt-update-error"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			p, params, verifier := vmProvider(t)
			addScratch(t, p, params)
			_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
			cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			vmName := r.Attempt.Worker.Name
			vmi, _ := p.VMClient.Resource(worker.VMIResource).Namespace("control").Get(ctx, vmName, metav1.GetOptions{})
			_ = unstructured.SetNestedField(vmi.Object, "Running", "status", "phase")
			_, _ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Update(ctx, vmi, metav1.UpdateOptions{})
			pod, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
			pod.Status.Phase = corev1.PodRunning
			pod.Finalizers = []string{"other.example/retain"}
			pod.Annotations["other.example/note"] = "preserve"
			_, _ = p.Client.CoreV1().Pods("control").Update(ctx, pod, metav1.UpdateOptions{})
			blocked := true
			switch scenario {
			case "early-abandonment":
				_ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Delete(ctx, vmName, metav1.DeleteOptions{})
				_ = p.Client.CoreV1().Pods("control").Delete(ctx, pod.Name, metav1.DeleteOptions{})
			case "launcher-list-error":
				p.Client.(*fake.Clientset).PrependReactor("list", "pods", func(ktesting.Action) (bool, runtime.Object, error) {
					if blocked {
						return true, nil, errors.New("transient launcher list error")
					}
					return false, nil, nil
				})
			case "halt-update-error":
				p.VMClient.(*dynamicfake.FakeDynamicClient).PrependReactor("update", "virtualmachines", func(ktesting.Action) (bool, runtime.Object, error) {
					if blocked {
						return true, nil, errors.New("transient Halted update error")
					}
					return false, nil, nil
				})
			}
			if err := p.cleanupVM(ctx, cm, r); err == nil {
				t.Fatal("blocked stop unexpectedly clean")
			}
			cm, stored, _ := p.Store.Load(ctx, identity(params.Pvc))
			if stored.Attempt.VM.StopRequestedAt == "" || stored.Attempt.VM.WritersStoppedAt != "" {
				t.Fatal("stop intent or cessation incorrect")
			}
			stopIntent := stored.Attempt.VM.StopRequestedAt
			vm, _ := p.VMClient.Resource(worker.VMResource).Namespace("control").Get(ctx, vmName, metav1.GetOptions{})
			strategy, _, _ := unstructured.NestedString(vm.Object, "spec", "runStrategy")
			if strategy != "Once" {
				t.Fatal("blocked VM already halted")
			}
			if scenario == "halt-update-error" {
				retained, _ := p.Client.CoreV1().Pods("control").Get(ctx, pod.Name, metav1.GetOptions{})
				if !hasWriterFinalizer(retained) {
					t.Fatal("failed Halted update lost evidence retention")
				}
			}
			blocked = false
			if scenario == "early-abandonment" {
				_, _ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Create(ctx, vmi, metav1.CreateOptions{})
				_, _ = p.Client.CoreV1().Pods("control").Create(ctx, pod, metav1.CreateOptions{})
			}
			restarted := &Provider{Client: p.Client, Store: p.Store, VMClient: p.VMClient}
			_ = restarted.cleanupVM(ctx, cm, stored)
			vm, _ = p.VMClient.Resource(worker.VMResource).Namespace("control").Get(ctx, vmName, metav1.GetOptions{})
			strategy, _, _ = unstructured.NestedString(vm.Object, "spec", "runStrategy")
			if strategy != "Halted" || identity(vm) != *r.Attempt.Worker {
				t.Fatal("pending stop did not halt exact VM after recovery")
			}
			_, stored, _ = p.Store.Load(ctx, identity(params.Pvc))
			if stored.Attempt.VM.StopRequestedAt != stopIntent || stored.Attempt.VM.WritersStoppedAt != "" || stored.Attempt.VM.VMI == nil || len(stored.Attempt.VM.Launchers) != 1 {
				t.Fatal("rediscovery lost intent, identities, or invented cessation")
			}
			retained, _ := p.Client.CoreV1().Pods("control").Get(ctx, pod.Name, metav1.GetOptions{})
			own := 0
			for _, f := range retained.Finalizers {
				if f == worker.WriterFinalizer {
					own++
				}
			}
			if own != 1 || len(retained.Finalizers) != 2 || retained.Annotations["other.example/note"] != "preserve" || retained.UID != pod.UID {
				t.Fatal("retention duplicated or changed unrelated metadata")
			}
			if _, err := p.Client.CoreV1().PersistentVolumeClaims("control").Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{}); err != nil {
				t.Fatal("dependency removed before cessation")
			}
		})
	}
}
