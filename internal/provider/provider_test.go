package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

const installation = "11111111-1111-1111-1111-111111111111"

var success string

func TestMain(m *testing.M) {
	data, err := os.ReadFile("../../testdata/protocol/success.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	success = string(data)
	os.Exit(m.Run())
}

func fixtureProvider(t *testing.T) (*Provider, machinery.PopulatorParams, *corev1.Pod) {
	t.Helper()
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "claim", Namespace: "tenant", UID: "claim-uid", Annotations: map[string]string{state.Prefix + "phase": "succeeded"}}}
	prime := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "prime", Namespace: "control", UID: "prime-uid", Annotations: map[string]string{state.Prefix + "request-record-uid": "record-uid"}}, Spec: corev1.PersistentVolumeClaimSpec{VolumeName: "pv"}}
	r := state.New(installation, identity(claim), identity(prime))
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.Input = &state.Input{Source: state.Identity{Namespace: "tenant", Name: "source", UID: "source-uid"}, Image: "registry.test/fixture:v1", ResolvedDigest: "registry.test/fixture@sha256:" + strings.Repeat("a", 64), Credential: state.Credential{Mode: "anonymous"}}
	r.Attempt.Invocation = &state.Invocation{Image: "registry.test/worker@sha256:" + strings.Repeat("b", 64), ServiceAccount: "worker", StorageClass: "standard"}
	r.Attempt.Scratch = &state.Identity{Namespace: "control", Name: state.Name("scratch", installation, "tenant", "claim-uid", 1), UID: "scratch-uid"}
	pod := worker.Pod(r, "registry.test/worker@sha256:"+strings.Repeat("b", 64), "worker")
	pod.UID = "worker-uid"
	r.Attempt.Worker = &state.Identity{Namespace: pod.Namespace, Name: pod.Name, UID: string(pod.UID)}
	r.Attempt.State = "running"
	r.Cleanup.Worker = "pending"
	r.Cleanup.Scratch = "pending"
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: state.Name("request", installation, "tenant", "claim-uid", 0), Namespace: "control", UID: "record-uid", Labels: map[string]string{state.Prefix + "installation-id": installation, state.Prefix + "request-uid": "claim-uid", state.Prefix + "component": "request-state"}}, Data: map[string]string{"request.json": string(data)}}
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pv", UID: "pv-uid"}, Spec: corev1.PersistentVolumeSpec{ClaimRef: &corev1.ObjectReference{Name: "prime", Namespace: "control", UID: "prime-uid"}}}
	client := fake.NewClientset(claim, prime, cm, pod, pv)
	eventNumber := 0
	client.PrependReactor("create", "events", func(a ktesting.Action) (bool, runtime.Object, error) {
		event := a.(ktesting.CreateAction).GetObject().(*corev1.Event)
		if event.Name == "" {
			eventNumber++
			event.Name = fmt.Sprintf("event-%d", eventNumber)
		}
		return false, nil, nil
	})
	p := &Provider{Client: client, Store: state.Store{Client: client, Namespace: "control", InstallationID: installation}, WorkerImage: pod.Spec.Containers[0].Image, WorkerServiceAccount: "worker", StorageClass: "standard"}
	return p, machinery.PopulatorParams{Pvc: claim, PvcPrime: prime}, pod
}
func terminate(t *testing.T, p *Provider, pod *corev1.Pod, message string, code int32) {
	t.Helper()
	pod.Status.Phase = corev1.PodSucceeded
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: worker.ContainerName, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: message, ExitCode: code}}}}
	if _, err := p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(context.Background(), pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
}
func TestCompletionRequiresTrustedWorker(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		code          int32
		wrongUID      bool
	}{{"forged annotations", "", 0, false}, {"nonzero", success, 1, false}, {"duplicate", strings.Replace(success, `"schemaVersion":`, `"schemaVersion":1,"schemaVersion":`, 1), 0, false}, {"oversized", strings.Repeat("x", 2049), 0, false}, {"stale", success, 0, true}} {
		t.Run(tc.name, func(t *testing.T) {
			p, params, pod := fixtureProvider(t)
			if tc.wrongUID {
				pod.UID = "stale"
			}
			terminate(t, p, pod, tc.message, tc.code)
			done, _ := p.Complete(context.Background(), params)
			if done {
				t.Fatal("false completion")
			}
		})
	}
}
func TestDurableResultBeforeHandoffAndCorrectBinding(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	done, err := p.Complete(context.Background(), params)
	if err != nil || !done {
		t.Fatalf("completion %t %v", done, err)
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil || r.Result == nil || r.Phase == "succeeded" {
		t.Fatalf("missing durable binding-stage evidence: %+v %v", r, err)
	}
	claim, _ := p.Client.CoreV1().PersistentVolumeClaims("tenant").Get(context.Background(), "claim", metav1.GetOptions{})
	claim.Spec.VolumeName = "pv"
	claim.Status.Phase = corev1.ClaimBound
	_, _ = p.Client.CoreV1().PersistentVolumeClaims("tenant").Update(context.Background(), claim, metav1.UpdateOptions{})
	p.observeOnce(context.Background())
	_, r, _ = p.Store.Load(context.Background(), identity(params.Pvc))
	if r.Phase == "succeeded" {
		t.Fatal("wrong PV claim UID accepted")
	}
	pv, _ := p.Client.CoreV1().PersistentVolumes().Get(context.Background(), "pv", metav1.GetOptions{})
	pv.Spec.ClaimRef = &corev1.ObjectReference{Name: "claim", Namespace: "tenant", UID: "claim-uid"}
	_, _ = p.Client.CoreV1().PersistentVolumes().Update(context.Background(), pv, metav1.UpdateOptions{})
	p.observeOnce(context.Background())
	_, r, _ = p.Store.Load(context.Background(), identity(params.Pvc))
	if r.Phase != "succeeded" {
		t.Fatal("expected binding not reported")
	}
}

func TestPopulateNoopWhenOriginalAlreadyBound(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	if done, err := p.Complete(context.Background(), params); err != nil || !done {
		t.Fatalf("completion %t %v", done, err)
	}
	claim, err := p.Client.CoreV1().PersistentVolumeClaims("tenant").Get(context.Background(), "claim", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	claim.Spec.VolumeName = "pv"
	claim.Status.Phase = corev1.ClaimBound
	if _, err = p.Client.CoreV1().PersistentVolumeClaims("tenant").Update(context.Background(), claim, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	params.Pvc = claim
	if err := p.Populate(context.Background(), params); err != nil {
		t.Fatalf("bound Populate must be a no-op, got %v", err)
	}
}
func TestRecordWriteFailureBlocksHandoff(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	p.Client.(*fake.Clientset).PrependReactor("update", "configmaps", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, state.ErrRecovery })
	done, err := p.Complete(context.Background(), params)
	if err == nil || done {
		t.Fatal("failed durable write authorized handoff")
	}
}

func TestInterruptedHandoffPreservesVerifiedOutput(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	if done, err := p.Complete(context.Background(), params); err != nil || !done {
		t.Fatalf("verify: %v", err)
	}
	// Simulate controller replacement and a temporarily inaccessible PV.
	p = &Provider{Client: p.Client, Store: p.Store, WorkerImage: p.WorkerImage, WorkerServiceAccount: p.WorkerServiceAccount}
	p.Client.(*fake.Clientset).PrependReactor("get", "persistentvolumes", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("API unavailable") })
	p.Client.(*fake.Clientset).ClearActions()
	for i := 0; i < 3; i++ {
		p.observeOnce(context.Background())
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Result == nil || r.Phase != "in-progress" || r.Stage != "binding" || r.Cycle.AttemptsStarted != 1 {
		t.Fatalf("lost verified output: %+v", r)
	}
	for _, a := range p.Client.(*fake.Clientset).Actions() {
		if a.GetVerb() == "delete" || a.GetVerb() == "create" && a.GetResource().Resource == "pods" {
			t.Fatalf("uncertain binding mutated writer/storage: %v", a)
		}
	}
	if _, err := p.Client.CoreV1().PersistentVolumeClaims("control").Get(context.Background(), "prime", metav1.GetOptions{}); err != nil {
		t.Fatal("verified output prime deleted")
	}
}
func addScratch(t *testing.T, p *Provider, params machinery.PopulatorParams) *corev1.PersistentVolumeClaim {
	t.Helper()
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	pvc := p.scratch(r)
	pvc.UID = "scratch-uid"
	pvc, err = p.Client.CoreV1().PersistentVolumeClaims("control").Create(context.Background(), pvc, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return pvc
}
func TestCleanupErrorsRetainObligationsAndStopWriterFirst(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	addScratch(t, p, params)
	client := p.Client.(*fake.Clientset)
	blocked := true
	client.PrependReactor("delete", "pods", func(ktesting.Action) (bool, runtime.Object, error) {
		if blocked {
			return true, nil, errors.New("API unavailable")
		}
		return false, nil, nil
	})
	if err := p.Cleanup(context.Background(), params); err == nil {
		t.Fatal("failed writer cleanup reported complete")
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Cleanup.Worker != "pending" || r.Cleanup.Scratch != "pending" {
		t.Fatal("cleanup obligations lost")
	}
	for _, a := range client.Actions() {
		if a.GetVerb() == "delete" && a.GetResource().Resource == "persistentvolumeclaims" {
			t.Fatal("scratch deleted while writer exists")
		}
	}
	blocked = false
	client.ClearActions()
	if err := p.Cleanup(context.Background(), params); err == nil {
		t.Fatal("deletion request is not confirmed disappearance")
	}
	for _, a := range client.Actions() {
		if a.GetVerb() == "delete" && a.GetResource().Resource == "persistentvolumeclaims" {
			t.Fatal("scratch deleted before confirming stopped writer")
		}
	}
	client.PrependReactor("delete", "persistentvolumeclaims", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("API unavailable") })
	if err := p.Cleanup(context.Background(), params); err == nil {
		t.Fatal("failed scratch deletion reported complete")
	}
	_, r, err = p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Cleanup.Scratch != "pending" {
		t.Fatal("scratch obligation lost after API error")
	}
}
func TestCleanupLeavesWrongOwnedResourcesUntouched(t *testing.T) {
	for _, resource := range []string{"worker", "scratch"} {
		t.Run(resource, func(t *testing.T) {
			p, params, pod := fixtureProvider(t)
			scratch := addScratch(t, p, params)
			if resource == "worker" {
				pod.UID = "someone-else"
				if _, err := p.Client.CoreV1().Pods("control").Update(context.Background(), pod, metav1.UpdateOptions{}); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := p.Client.CoreV1().Pods("control").Delete(context.Background(), pod.Name, metav1.DeleteOptions{}); err != nil {
					t.Fatal(err)
				}
				scratch.UID = "someone-else"
				if _, err := p.Client.CoreV1().PersistentVolumeClaims("control").Update(context.Background(), scratch, metav1.UpdateOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			p.Client.(*fake.Clientset).ClearActions()
			if err := p.Cleanup(context.Background(), params); err != state.ErrRecovery {
				t.Fatalf("expected recovery, got %v", err)
			}
			for _, a := range p.Client.(*fake.Clientset).Actions() {
				if a.GetVerb() == "delete" {
					t.Fatal("deleted wrong-owned resource")
				}
			}
		})
	}
}
func TestUnsupportedStorageChargesPreflightWithoutLaunch(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	cm, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	// Set up the durable uncharged admission state, not an already accepted invocation.
	r = state.New(installation, identity(params.Pvc), identity(params.PvcPrime))
	data, _ := json.Marshal(r)
	cm.Data["request.json"] = string(data)
	if _, err := p.Client.CoreV1().ConfigMaps("control").Update(context.Background(), cm, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	params.Unstructured = &unstructured.Unstructured{Object: map[string]interface{}{"apiVersion": "bootc-volume-populator.redhat-cop.com/v1alpha1", "kind": "BootcImage", "metadata": map[string]interface{}{"name": "source", "namespace": "tenant", "uid": "source-uid"}, "spec": map[string]interface{}{"image": "registry.test/fixture:v1"}}}
	params.StorageClass = &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "unsupported"}}
	p.StorageClass = "standard"
	p.Client.(*fake.Clientset).ClearActions()
	if err := p.Populate(context.Background(), params); err == nil || err.Error() != "UnsupportedConfiguration" {
		t.Fatalf("expected unsupported, got %v", err)
	}
	_, r, err = p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Cycle.AttemptsStarted != 1 || r.Phase != "failed" || r.Attempt.Worker != nil {
		t.Fatal("unsupported preflight failed to retain one stopped attempt")
	}
	for _, a := range p.Client.(*fake.Clientset).Actions() {
		if a.GetVerb() == "create" && (a.GetResource().Resource == "pods" || a.GetResource().Resource == "persistentvolumeclaims") {
			t.Fatal("unsupported storage launched resources")
		}
	}
}

func TestSuccessfulTerminationWaitsForAggregatePodPhase(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	current, err := p.Client.CoreV1().Pods(pod.Namespace).Get(context.Background(), pod.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	current.Status.Phase = corev1.PodRunning
	if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(context.Background(), current, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if done, err := p.Complete(context.Background(), params); err != nil || done {
		t.Fatalf("nonterminal aggregate phase: done=%t err=%v", done, err)
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil || r.Phase == "failed" || r.Cycle.Terminal {
		t.Fatal("charged failure on status race")
	}
	current.Status.Phase = corev1.PodSucceeded
	if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(context.Background(), current, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if done, err := p.Complete(context.Background(), params); err != nil || !done {
		t.Fatalf("converged success: done=%t err=%v", done, err)
	}
}
