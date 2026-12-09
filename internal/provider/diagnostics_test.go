package provider

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestPodDiagnosticObservations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status corev1.PodStatus
		stage  string
	}{
		{"unknown", corev1.PodStatus{}, "provisioning"},
		{"unscheduled", corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Message: "SECRET"}}}, "scheduling"},
		{"image", corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff", Message: "SECRET"}}}}}, "pulling"},
		{"unclassified wait", corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "SECRET"}}}}}, "provisioning"},
		{"active", corev1.PodStatus{Phase: corev1.PodRunning}, "converting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage, _ := podDiagnostic(&corev1.Pod{Status: tc.status})
			if stage != tc.stage {
				t.Fatalf("got %s", stage)
			}
		})
	}
}

func TestDiagnosticTransitionsAndStaleFields(t *testing.T) {
	ctx := context.Background()
	p, params, _ := fixtureProvider(t)
	_, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	claim.Annotations["unrelated"] = "preserve"
	for _, key := range []string{"next-retry-at", "capacity-volume", "capacity-required-bytes", "capacity-available-bytes", "cleanup-reason"} {
		claim.Annotations[state.Prefix+key] = "forged"
	}
	if _, err = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(ctx, claim, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err = p.project(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	events, _ := p.Client.CoreV1().Events(claim.Namespace).List(ctx, metav1.ListOptions{})
	if len(events.Items) != 1 {
		t.Fatalf("event spam: %d", len(events.Items))
	}
	r.Stage = "pulling" // A changed stage with unchanged reason is still a transition.
	if err = p.project(ctx, r); err != nil {
		t.Fatal(err)
	}
	events, _ = p.Client.CoreV1().Events(claim.Namespace).List(ctx, metav1.ListOptions{})
	if len(events.Items) != 2 {
		t.Fatalf("missing stage event: %d", len(events.Items))
	}
	claim, _ = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Get(ctx, claim.Name, metav1.GetOptions{})
	if claim.Annotations["unrelated"] != "preserve" {
		t.Fatal("lost unrelated annotation")
	}
	for _, key := range []string{"next-retry-at", "capacity-volume", "capacity-required-bytes", "capacity-available-bytes", "cleanup-reason"} {
		if _, ok := claim.Annotations[state.Prefix+key]; ok {
			t.Fatalf("stale %s", key)
		}
	}
	r.Request.UID = "stale"
	if !errors.Is(p.project(ctx, r), state.ErrRecovery) {
		t.Fatal("accepted stale UID")
	}
}

func TestDiagnosticUpdateFailureEmitsNoEvent(t *testing.T) {
	ctx := context.Background()
	p, params, _ := fixtureProvider(t)
	_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	p.Client.(*fake.Clientset).PrependReactor("update", "persistentvolumeclaims", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("SECRET") })
	if err := p.project(ctx, r); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatal("unsafe update failure")
	}
	events, _ := p.Client.CoreV1().Events(r.Request.Namespace).List(ctx, metav1.ListOptions{})
	if len(events.Items) != 0 {
		t.Fatal("event on rejected projection")
	}
}

func TestDiagnosticMessagesAreClosed(t *testing.T) {
	for reason := range diagnosticActions {
		for _, version := range []int{1} {
			r := state.Record{SchemaVersion: version, Reason: reason, Failure: &state.Failure{Reason: "SECRET"}}
			message := populationMessage(r)
			if strings.Contains(message, "SECRET") || len(message) > 1000 {
				t.Fatalf("unsafe message %q", message)
			}
		}
	}
	if strings.Contains(populationMessage(state.Record{Reason: "SECRET"}), "SECRET") {
		t.Fatal("unknown reason echoed")
	}
}

func TestFixtureHostileOptionalFailurePreservesStage(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, `{"schemaVersion":1,"outcome":"failed","stage":"pulling","category":"CredentialRejected","message":"SECRET"}`, 1)
	done, _ := p.Complete(context.Background(), params)
	if done {
		t.Fatal("failure succeeded")
	}
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Stage != "pulling" || r.Failure.Stage != "pulling" || r.Failure.Category != "CredentialRejected" {
		t.Fatalf("lost failure: %+v", r.Failure)
	}
	events, _ := p.Client.CoreV1().Events(params.Pvc.Namespace).List(context.Background(), metav1.ListOptions{})
	for _, event := range events.Items {
		if strings.Contains(event.Message, "SECRET") {
			t.Fatal("optional text leaked")
		}
	}
}

func TestActiveDiagnosticNoopRepairsProjection(t *testing.T) {
	for _, name := range []string{"verifying", "terminal-pod"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			p, params, pod := fixtureProvider(t)
			cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "verifying":
				r.Stage = "verifying"
				r.Reason = "Verifying"
			case "terminal-pod":
				pod.Status.Phase = corev1.PodSucceeded
				if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			if err = p.observeActiveDiagnostic(ctx, cm, r); err != nil {
				t.Fatal(err)
			}
			claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if claim.Annotations[state.Prefix+"phase"] != r.Phase || claim.Annotations[state.Prefix+"stage"] != r.Stage {
				t.Fatal("forged projection retained")
			}
			if name == "terminal-pod" {
				want := string(pod.UID) + "/" + string(corev1.PodSucceeded)
				if claim.Annotations[ForceReconcileAnnotation] != want {
					t.Fatalf("wake annotation: got %q want %q", claim.Annotations[ForceReconcileAnnotation], want)
				}
			}
		})
	}
}

func TestWakeLibraryIdempotentPerTerminalKey(t *testing.T) {
	ctx := context.Background()
	p, params, pod := fixtureProvider(t)
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	pod.Status.Phase = corev1.PodSucceeded
	if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err = p.observeActiveDiagnostic(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rv := claim.ResourceVersion
	want := string(pod.UID) + "/" + string(corev1.PodSucceeded)
	if claim.Annotations[ForceReconcileAnnotation] != want {
		t.Fatalf("wake annotation: got %q want %q", claim.Annotations[ForceReconcileAnnotation], want)
	}
	if err = p.observeActiveDiagnostic(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	claim, err = p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if claim.ResourceVersion != rv {
		t.Fatal("idempotent wake should not rewrite the original PVC")
	}
	pod.Status.Phase = corev1.PodFailed
	if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err = p.observeActiveDiagnostic(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	claim, err = p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	failedKey := string(pod.UID) + "/" + string(corev1.PodFailed)
	if claim.Annotations[ForceReconcileAnnotation] != failedKey {
		t.Fatalf("wake should refresh on new terminal phase: got %q want %q", claim.Annotations[ForceReconcileAnnotation], failedKey)
	}
}

func TestObservedWaitsPreserveAttemptAndBudget(t *testing.T) {
	for _, runtimeName := range []string{"fixture"} {
		for _, driver := range []string{"complete", "observer"} {
			for _, tc := range []struct {
				name, stage, reason string
				status              corev1.PodStatus
			}{
				{"scheduling", "scheduling", "Scheduling", corev1.PodStatus{Phase: corev1.PodPending, Conditions: []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: "Unschedulable", Message: "SECRET"}}}},
				{"image-pull", "pulling", "Pulling", corev1.PodStatus{Phase: corev1.PodPending, ContainerStatuses: []corev1.ContainerStatus{{Name: worker.ContainerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff", Message: "SECRET"}}}}}},
			} {
				t.Run(runtimeName+"/"+driver+"/"+tc.name, func(t *testing.T) {
					ctx := context.Background()
					p, params, pod := fixtureProvider(t)
					cm, before, err := p.Store.Load(ctx, identity(params.Pvc))
					if err != nil {
						t.Fatal(err)
					}
					pod.Status = tc.status
					if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
						t.Fatal(err)
					}
					for poll := 0; poll < 3; poll++ {
						if driver == "complete" {
							done, e := p.Complete(ctx, params)
							if e != nil || done {
								t.Fatalf("wait completed or failed: %v %v", done, e)
							}
						} else if err = p.observeRequest(ctx, cm.Name); err != nil {
							t.Fatal(err)
						}
						_, r, e := p.Store.Load(ctx, before.Request)
						if e != nil {
							t.Fatal(e)
						}
						if r.Stage != tc.stage || r.Reason != tc.reason || r.Failure != nil || r.Result != nil || r.Attempt.State != "running" {
							t.Fatalf("wait became failure/completion: %+v", r)
						}
						if r.Cycle != before.Cycle || r.NextAttemptSequence != before.NextAttemptSequence || r.Attempt.Ordinal != before.Attempt.Ordinal || r.Attempt.Sequence != before.Attempt.Sequence || *r.Attempt.Worker != *before.Attempt.Worker {
							t.Fatal("wait changed attempt identity or retry budget")
						}
						claim, e := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
						if e != nil {
							t.Fatal(e)
						}
						a := claim.Annotations
						if a[state.Prefix+"stage"] != tc.stage || a[state.Prefix+"reason"] != tc.reason || a[state.Prefix+"attempt"] != before.Attempt.Worker.UID || a[state.Prefix+"attempt-number"] != "1" || a[state.Prefix+"retryable"] != "false" || a[state.Prefix+"next-retry-at"] != "" {
							t.Fatalf("incorrect wait projection: %+v", a)
						}
					}
					events, e := p.Client.CoreV1().Events(params.Pvc.Namespace).List(ctx, metav1.ListOptions{})
					if e != nil {
						t.Fatal(e)
					}
					if len(events.Items) != 1 {
						t.Fatalf("unchanged wait emitted %d events", len(events.Items))
					}
					// The same observed wait on a replaced Pod cannot alter trusted state.
					pod.UID = "replacement"
					if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
						t.Fatal(err)
					}
					if driver == "complete" {
						done, e := p.Complete(ctx, params)
						if done || !errors.Is(e, state.ErrRecovery) {
							t.Fatalf("accepted replaced waiting worker: %v %v", done, e)
						}
					} else if e := p.observeRequest(ctx, cm.Name); !errors.Is(e, state.ErrRecovery) {
						t.Fatalf("observer accepted replaced waiting worker: %v", e)
					}
					_, after, e := p.Store.Load(ctx, before.Request)
					if e != nil {
						t.Fatal(e)
					}
					if after.Failure != nil || after.Cycle != before.Cycle || *after.Attempt.Worker != *before.Attempt.Worker {
						t.Fatal("replaced worker changed durable failure/budget/identity")
					}
				})
			}
		}
	}

}

func TestStageAndDeadlineEventsDescribeTransition(t *testing.T) {
	ctx := context.Background()
	p, params, _ := fixtureProvider(t)
	_, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	r.Stage, r.Reason = "pulling", "RetryScheduled"
	r.Cycle.NextRetryAt = "2026-11-16T12:00:30Z"
	for _, change := range []func(){func() {}, func() { r.Stage = "converting" }, func() { r.Cycle.NextRetryAt = "2026-11-16T12:02:00Z" }} {
		change()
		if err = p.project(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	events, err := p.Client.CoreV1().Events(params.Pvc.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(events.Items) != 3 {
		t.Fatalf("expected three transition events: %d", len(events.Items))
	}
	messages := map[string]bool{}
	for _, event := range events.Items {
		messages[event.Message] = true
		if event.Type != corev1.EventTypeWarning {
			t.Fatalf("retry/failure transitions must be warnings: %+v", event)
		}
	}
	for _, want := range []struct{ stage, deadline string }{{"pulling", "2026-11-16T12:00:30Z"}, {"converting", "2026-11-16T12:00:30Z"}, {"converting", "2026-11-16T12:02:00Z"}} {
		found := false
		for message := range messages {
			if strings.Contains(message, "stage="+want.stage) && strings.Contains(message, "next-retry-at="+want.deadline) {
				found = true
			}
		}
		if !found {
			t.Fatalf("transition absent from event messages: %+v", want)
		}
	}
	hostile := populationMessage(state.Record{Reason: "Pending", Stage: "SECRET", Cycle: state.Cycle{NextRetryAt: "SECRET"}})
	if strings.Contains(hostile, "SECRET") {
		t.Fatal("unbounded stage/deadline echoed")
	}
	exhausted := populationMessage(state.Record{
		Reason:  "RetryExhausted",
		Phase:   "failed",
		Stage:   "preflight",
		Failure: &state.Failure{Reason: "RegistryUnavailable"},
		Attempt: &state.Attempt{Ordinal: 4},
	})
	if !strings.Contains(exhausted, "caused by RegistryUnavailable") || !strings.Contains(exhausted, diagnosticActions["RegistryUnavailable"]) || !strings.Contains(exhausted, "phase=failed") {
		t.Fatalf("retry exhaustion buried cause: %q", exhausted)
	}
	pullFailed := populationMessage(state.Record{
		Reason:  "ConversionFailed",
		Phase:   "failed",
		Stage:   "pulling",
		Failure: &state.Failure{Reason: "ConversionFailed", Stage: "pulling", Category: "ConversionFailed"},
	})
	if !strings.Contains(pullFailed, "source image pull inside the worker failed") || !strings.Contains(pullFailed, "stage=pulling") || !strings.Contains(pullFailed, "phase=failed") {
		t.Fatalf("pull-stage conversion failure stayed generic: %q", pullFailed)
	}
	if strings.Contains(pullFailed, "Simulated fixture") {
		t.Fatalf("converter-era diagnostics still say simulated fixture: %q", pullFailed)
	}
}

func TestPersistEmitsEventForEachConfigMapPhaseRevision(t *testing.T) {
	ctx := context.Background()
	p, params, _ := fixtureProvider(t)
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	r.Phase, r.Stage, r.Reason = "in-progress", "provisioning", "Provisioning"
	if cm, r, err = p.persist(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	r.Stage, r.Reason = "converting", "Converting"
	if cm, r, err = p.persist(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	r.Phase, r.Stage, r.Reason = "failed", "converting", "ConversionFailed"
	r.FailAt("ConversionFailed", time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	if _, _, err = p.persist(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	events, err := p.Client.CoreV1().Events(params.Pvc.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(events.Items) < 3 {
		t.Fatalf("expected an event per ConfigMap population revision: %d", len(events.Items))
	}
	var sawFailure bool
	for _, event := range events.Items {
		if event.Reason == "ConversionFailed" {
			sawFailure = true
			if event.Type != corev1.EventTypeWarning {
				t.Fatalf("failure event type: %+v", event)
			}
			if !strings.Contains(event.Message, diagnosticActions["ConversionFailed"]) || !strings.Contains(event.Message, "phase=failed") {
				t.Fatalf("failure event missing full description: %q", event.Message)
			}
		}
	}
	if !sawFailure {
		t.Fatal("missing terminal failure event")
	}
}

func TestConverterActiveDiagnosticAcceptsConverterPod(t *testing.T) {
	ctx := context.Background()
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "claim", Namespace: "tenant", UID: "claim-uid"}}
	prime := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "prime", Namespace: "control", UID: "prime-uid"}}
	r := state.New(installation, identity(claim), identity(prime))
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.Input = &state.Input{Source: state.Identity{Namespace: "tenant", Name: "source", UID: "source-uid"}, Image: "registry.test/bootc:v1", ResolvedDigest: "registry.test/bootc@sha256:" + strings.Repeat("a", 64), Credential: state.Credential{Mode: "anonymous"}}
	r.Attempt.Invocation = &state.Invocation{StopVersion: 1, Image: "registry.test/converter@sha256:" + strings.Repeat("b", 64), ServiceAccount: "worker", StorageClass: "standard", WorkerMode: worker.ModeConverter, RunID: "claim-uid", OutputMode: "block"}
	r.Attempt.Scratch = &state.Identity{Namespace: "control", Name: state.Name("scratch", installation, "tenant", "claim-uid", 1), UID: "scratch-uid"}
	resources := corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2"), corev1.ResourceMemory: resource.MustParse("8Gi")}, Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("16Gi")}}
	entrypointCM := "bootc-converter-entrypoint"
	pod := worker.DesiredPod(r, worker.ModeConverter, r.Attempt.Invocation.Image, r.Attempt.Invocation.ServiceAccount, "", entrypointCM, resources)
	pod.UID = "worker-uid"
	pod.Status = corev1.PodStatus{Phase: corev1.PodRunning}
	r.Attempt.Worker = &state.Identity{Namespace: pod.Namespace, Name: pod.Name, UID: string(pod.UID)}
	r.Attempt.State = "running"
	r.Stage, r.Reason = "converting", "Converting"
	r.Cleanup.Worker, r.Cleanup.Scratch = "pending", "pending"
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: state.Name("request", installation, "tenant", "claim-uid", 0), Namespace: "control", UID: "record-uid", Labels: map[string]string{state.Prefix + "installation-id": installation, state.Prefix + "request-uid": "claim-uid", state.Prefix + "component": "request-state"}}, Data: map[string]string{"request.json": string(data)}}
	client := fake.NewClientset(claim, prime, cm, pod)
	p := &Provider{Client: client, Store: state.Store{Client: client, Namespace: "control", InstallationID: installation}, WorkerImage: r.Attempt.Invocation.Image, WorkerServiceAccount: "worker", WorkerEntrypointConfigMap: entrypointCM, WorkerMode: worker.ModeConverter, WorkerResources: resources, StorageClass: "standard"}
	if err := p.observeActiveDiagnostic(ctx, cm, r); err != nil {
		t.Fatalf("converter observation rejected live worker: %v", err)
	}
}
