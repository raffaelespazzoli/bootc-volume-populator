package provider

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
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
		for _, version := range []int{1, 2, 3} {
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

func TestGuestFailureDiagnosticStages(t *testing.T) {
	for _, runtimeName := range []string{"vm", "appliance"} {
		for _, stage := range []string{"pulling", "converting", "verifying"} {
			t.Run(runtimeName+"/"+stage, func(t *testing.T) {
				ctx := context.Background()
				p, params, verifier := vmProvider(t)
				if runtimeName == "appliance" {
					p, params, _, verifier = applianceFixture(t)
				}
				var result map[string]any
				if err := json.Unmarshal([]byte(verifier.Status.ContainerStatuses[0].State.Terminated.Message), &result); err != nil {
					t.Fatal(err)
				}
				result["outcome"] = "failed"
				result["stage"] = stage
				result["category"] = "ConversionFailed"
				result["converterExitCode"] = 1
				result["bytes"] = 0
				result["sha256"] = ""
				wire, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				verifier.Status.ContainerStatuses[0].State.Terminated.Message = string(wire)
				verifier.Status.ContainerStatuses[0].State.Terminated.ExitCode = 1
				verifier.Status.Phase = corev1.PodFailed
				if _, err = p.Client.CoreV1().Pods(verifier.Namespace).UpdateStatus(ctx, verifier, metav1.UpdateOptions{}); err != nil {
					t.Fatal(err)
				}
				done, _ := p.Complete(ctx, params)
				if done {
					t.Fatal("failure authorized completion")
				}
				_, r, err := p.Store.Load(ctx, identity(params.Pvc))
				if err != nil {
					t.Fatal(err)
				}
				if r.Failure == nil || r.Stage != stage || r.Failure.Stage != stage || r.Failure.Category != "ConversionFailed" {
					t.Fatalf("lost validated failure: stage=%s failure=%+v", r.Stage, r.Failure)
				}
			})
		}
	}
}

func TestActiveDiagnosticNoopRepairsProjection(t *testing.T) {
	for _, name := range []string{"verifying", "terminal-pod", "vm-no-launcher"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			p, params, pod := fixtureProvider(t)
			if name == "vm-no-launcher" {
				p, params, _ = vmProvider(t)
			}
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
		})
	}
}

func TestObservedWaitsPreserveAttemptAndBudget(t *testing.T) {
	for _, runtimeName := range []string{"fixture", "appliance", "vm"} {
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
					if runtimeName == "appliance" {
						p, params, pod, _ = applianceFixture(t)
					}
					if runtimeName == "vm" {
						p, params, _ = vmProvider(t)
						var e error
						pod, e = p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
						if e != nil {
							t.Fatal(e)
						}
						vmis, e := p.VMClient.Resource(worker.VMIResource).Namespace("control").List(ctx, metav1.ListOptions{})
						if e != nil || len(vmis.Items) != 1 {
							t.Fatal("VMI fixture", e)
						}
						vmi := &vmis.Items[0]
						if e = unstructured.SetNestedField(vmi.Object, "Running", "status", "phase"); e != nil {
							t.Fatal(e)
						}
						if _, e = p.VMClient.Resource(worker.VMIResource).Namespace("control").Update(ctx, vmi, metav1.UpdateOptions{}); e != nil {
							t.Fatal(e)
						}
						pod.Status = tc.status
						if _, e = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); e != nil {
							t.Fatal(e)
						}
						cm, r, e := p.Store.Load(ctx, identity(params.Pvc))
						if e != nil {
							t.Fatal(e)
						}
						_, _, stopped, e := p.observeVM(ctx, cm, r)
						if e != nil || stopped {
							t.Fatal("active launcher discovery", e)
						}
					}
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
}
