package provider

import (
	"context"
	"strconv"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// diagnosticActions is deliberately closed: neither worker optional text nor
// Kubernetes error/message fields are suitable for public diagnostics.
var diagnosticActions = map[string]string{
	"Pending":                  "preflight is pending; inspect source and selected credential configuration",
	"Provisioning":             "preparing request resources; inspect scratch and output PVCs",
	"Scheduling":               "worker is waiting for scheduling; inspect placement, resource availability and PVC binding",
	"Pulling":                  "worker image startup is waiting; inspect image availability and runtime imagePullSecrets",
	"Converting":               "worker runtime is active; live guest conversion progress is unavailable",
	"Verifying":                "checking persisted worker result and output; wait for independent verification",
	"Binding":                  "verified output is awaiting library PV handoff; inspect original PVC and expected PV",
	"Succeeded":                "verified output is bound to the original PVC",
	"InvalidSource":            "correct the BootcImage registry/repository and tag or digest",
	"CredentialUnavailable":    "check the selected Secret name, supported data and read authorization",
	"CredentialRejected":       "correct the selected registry credentials and repository access; no credential fallback occurs",
	"UnsupportedConfiguration": "check supported storage mode, class, placement and pinned tooling; raw output capacity is planned from the source manifest inside the guest",
	"InsufficientCapacity":     "provide sufficient capacity for the source disk layout; inspect capacity annotations and the measured storage profile",
	"RegistryUnavailable":      "check registry connectivity and availability",
	"StorageUnavailable":       "check the storage provisioner and volume availability",
	"WorkerInterrupted":        "inspect worker infrastructure interruption and node availability",
	"ConversionFailed":         "inspect source bootc compatibility and pinned builder configuration",
	"OutputVerificationFailed": "persisted output could not be verified; inspect the supported output and storage profile",
	"RetryScheduled":           "a bounded automatic retry is scheduled; inspect next-retry-at and the retained failure",
	"RetryExhausted":           "automatic retry budget is exhausted; correct the source or selected credential input before reopening",
	"ResultInvalid":            "worker result is missing or invalid; administrator inspection is required",
	"StateRecoveryRequired":    "trusted state or resource identity requires administrator inspection; preserve retained resources",
	"CleanupPending":           "owned temporary resource cleanup is pending; inspect cleanup diagnostics",
	"CleanupRequired":          "retained resources require administrator inspection; see cleanup-recovery documentation",
}

func populationMessage(r state.Record) string {
	prefix := "Simulated fixture population: "
	if r.SchemaVersion == 2 {
		prefix = "VM population: "
	}
	if r.SchemaVersion == 3 {
		prefix = "Appliance population: "
	}
	reason := r.Reason
	action, ok := diagnosticActions[reason]
	if !ok {
		reason, action = "StateRecoveryRequired", diagnosticActions["StateRecoveryRequired"]
	}
	message := prefix + reason + "; " + action
	switch r.Stage {
	case "preflight", "provisioning", "scheduling", "pulling", "converting", "verifying", "binding", "cleanup", "complete":
		message += "; stage=" + r.Stage
	}
	if deadline, err := time.Parse(time.RFC3339Nano, r.Cycle.NextRetryAt); err == nil {
		message += "; next-retry-at=" + deadline.UTC().Format(time.RFC3339Nano)
	}
	if r.Attempt != nil {
		message += "; attempt-number=" + strconv.Itoa(r.Attempt.Ordinal)
	}
	if r.Failure != nil && (reason == "RetryScheduled" || reason == "RetryExhausted") {
		if a, ok := diagnosticActions[r.Failure.Reason]; ok {
			message += "; failure=" + r.Failure.Reason + "; " + a
		}
	}
	if f := r.CapacityFailure(); f != nil && f.Reason == "InsufficientCapacity" {
		message += " " + f.Volume + " requiredBytes=" + strconv.FormatInt(f.RequiredBytes, 10) + " availableBytes=" + strconv.FormatInt(f.AvailableBytes, 10)
	}
	return message
}

func diagnosticTransition(previous, fields map[string]string) bool {
	for _, key := range []string{"phase", "stage", "reason", "attempt", "attempt-number", "next-retry-at"} {
		if previous[state.Prefix+key] != fields[key] {
			return true
		}
	}
	return false
}

// podDiagnostic uses stable structured observations, never free text. Pending
// image startup does not imply a guest registry failure or spend retry budget.
func podDiagnostic(pod *corev1.Pod) (string, string) {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodScheduled && condition.Status == corev1.ConditionFalse {
			return "scheduling", "Scheduling"
		}
	}
	for _, statuses := range [][]corev1.ContainerStatus{pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses} {
		for _, status := range statuses {
			if status.State.Waiting != nil {
				switch status.State.Waiting.Reason {
				case "ErrImagePull", "ImagePullBackOff":
					return "pulling", "Pulling"
				}
			}
		}
	}
	if pod.Status.Phase == corev1.PodRunning {
		return "converting", "Converting"
	}
	return "provisioning", "Provisioning"
}

// Caller has validated the exact worker identity and invocation. Do not allow
// an active-pod observation to replace a failure, verifier stage or result.
func (p *Provider) observePodDiagnostic(ctx context.Context, cm *corev1.ConfigMap, r state.Record, pod *corev1.Pod) error {
	if r.Result != nil || r.Failure != nil || r.Stage == "verifying" || r.Attempt == nil || r.Attempt.State != "running" {
		return nil
	}
	stage, reason := podDiagnostic(pod)
	if r.Stage != stage || r.Reason != reason {
		r.Stage, r.Reason = stage, reason
		if _, err := p.Store.Save(ctx, cm, r); err != nil {
			return safe(err)
		}
	}
	return p.project(ctx, r)
}

// observeActiveDiagnostic reads fresh identity-checked resources independently
// of cleanup observations so diagnostic writes cannot hold writer cessation.
func (p *Provider) observeActiveDiagnostic(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if r.Attempt == nil || r.Attempt.Worker == nil || r.Attempt.State != "running" || r.Failure != nil || r.Result != nil || r.Stage == "verifying" {
		return p.project(ctx, r)
	}
	id := r.Attempt.Worker
	if r.SchemaVersion == 2 {
		if r.Attempt.VM == nil || len(r.Attempt.VM.Launchers) != 1 {
			return p.project(ctx, r)
		}
		id = &r.Attempt.VM.Launchers[0]
	}
	pod, err := p.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
	if err != nil {
		return vmSafe(err)
	}
	if identity(pod) != *id || pod.DeletionTimestamp != nil {
		return state.ErrRecovery
	}
	switch r.SchemaVersion {
	case 1:
		if !worker.Matches(pod, worker.Pod(r, "", "")) {
			return state.ErrRecovery
		}
	case 2:
		if !launcherAllowed(pod, r) || !placementMatches(r, pod.Spec.NodeName) {
			return state.ErrRecovery
		}
	case 3:
		desired, e := worker.AppliancePod(r)
		if e != nil || !applianceMatches(pod, desired) || !appliancePlacementMatches(r, pod.Spec.NodeName) {
			return state.ErrRecovery
		}
	default:
		return state.ErrRecovery
	}
	if pod.Status.Phase == corev1.PodFailed || pod.Status.Phase == corev1.PodSucceeded {
		return p.project(ctx, r)
	}
	return p.observePodDiagnostic(ctx, cm, r, pod)
}
