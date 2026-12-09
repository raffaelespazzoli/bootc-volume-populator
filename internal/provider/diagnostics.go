package provider

import (
	"context"
	"strconv"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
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
	"InvalidSource":            "correct the BootcImage registry/repository and tag or digest; the registry reported the source as missing or mismatched",
	"CredentialUnavailable":    "check the selected Secret name, supported data and read authorization",
	"CredentialRejected":       "correct the selected registry credentials and repository access; no credential fallback occurs",
	"UnsupportedConfiguration": "check supported storage mode, class, placement, SCC binding and pinned tooling; raw output capacity is planned from the source manifest inside the guest",
	"InsufficientCapacity":     "provide sufficient capacity for the source disk layout; inspect capacity annotations and the measured storage profile",
	"RegistryUnavailable":      "worker could not pull the source image; check registry connectivity, TLS trust, auth file format and temporary registry outages",
	"StorageUnavailable":       "check the storage provisioner and volume availability",
	"WorkerInterrupted":        "inspect worker infrastructure interruption and node availability",
	"ConversionFailed":         "image-builder conversion failed; inspect source bootc compatibility and pinned builder configuration",
	"OutputVerificationFailed": "persisted output could not be verified; inspect the supported output and storage profile",
	"RetryScheduled":           "a bounded automatic retry is scheduled; inspect next-retry-at and the retained failure",
	"RetryExhausted":           "automatic retry budget is exhausted; correct the source or selected credential input before reopening",
	"ResultInvalid":            "worker result is missing or invalid; administrator inspection is required",
	"StateRecoveryRequired":    "trusted state or resource identity requires administrator inspection; preserve retained resources",
	"CleanupPending":           "owned temporary resource cleanup is pending; inspect cleanup diagnostics",
	"CleanupRequired":          "retained resources require administrator inspection; see cleanup-recovery documentation",
}

func populationMessage(r state.Record) string {
	prefix := "Bootc volume population: "
	reason := r.Reason
	action, ok := diagnosticActions[reason]
	if !ok {
		reason, action = "StateRecoveryRequired", diagnosticActions["StateRecoveryRequired"]
	}
	// Prefer the failure's own stage when projecting terminal worker outcomes.
	stage := r.Stage
	if r.Failure != nil && r.Failure.Stage != "" {
		switch r.Failure.Stage {
		case "preflight", "provisioning", "scheduling", "pulling", "converting", "verifying", "binding", "cleanup", "complete":
			stage = r.Failure.Stage
		}
	}
	if reason == "ConversionFailed" && stage == "pulling" {
		action = "source image pull inside the worker failed before image-builder ran; check registry auth, TLS trust and network"
	}
	message := prefix + reason + "; " + action
	// Always surface the retained Failure with its curated action text so tenant
	// events carry a full closed-vocabulary error description.
	if r.Failure != nil {
		cause := r.Failure.Reason
		causeAction, causeOK := diagnosticActions[cause]
		if !causeOK {
			cause, causeAction = "StateRecoveryRequired", diagnosticActions["StateRecoveryRequired"]
		}
		if reason == "RetryScheduled" || reason == "RetryExhausted" || cause != reason {
			message = prefix + reason + "; caused by " + cause + "; " + causeAction + "; " + action
		}
		if reason == "ConversionFailed" && stage == "pulling" {
			message = prefix + reason + "; " + action
			if cause != reason {
				message += "; caused by " + cause + "; " + causeAction
			}
		}
	}
	switch r.Phase {
	case "pending", "in-progress", "failed", "succeeded":
		message += "; phase=" + r.Phase
	}
	switch stage {
	case "preflight", "provisioning", "scheduling", "pulling", "converting", "verifying", "binding", "cleanup", "complete":
		message += "; stage=" + stage
	}
	if deadline, err := time.Parse(time.RFC3339Nano, r.Cycle.NextRetryAt); err == nil {
		message += "; next-retry-at=" + deadline.UTC().Format(time.RFC3339Nano)
	}
	if r.Attempt != nil {
		message += "; attempt-number=" + strconv.Itoa(r.Attempt.Ordinal)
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

func populationEventWarning(r state.Record) bool {
	if r.Phase == "failed" || r.Failure != nil {
		return true
	}
	switch r.Reason {
	case "RetryScheduled", "RetryExhausted", "CleanupPending", "CleanupRequired", "StateRecoveryRequired":
		return true
	default:
		return false
	}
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
	diag.Info("observed worker status",
		"namespace", r.Request.Namespace,
		"name", r.Request.Name,
		"uid", r.Request.UID,
		"worker", pod.Name,
		"workerPhase", string(pod.Status.Phase),
		"stage", stage,
		"reason", reason,
		"previousStage", r.Stage,
		"previousReason", r.Reason,
	)
	if r.Stage != stage || r.Reason != reason {
		r.Stage, r.Reason = stage, reason
		_, _, err := p.persist(ctx, cm, r)
		return err
	}
	return p.project(ctx, r)
}

// observeActiveDiagnostic reads fresh identity-checked resources independently
// of cleanup observations so diagnostic writes cannot hold writer cessation.
func (p *Provider) observeActiveDiagnostic(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if r.SchemaVersion != 1 {
		return providerRecovery("active diagnostic unsupported schema version")
	}
	if r.Attempt == nil || r.Attempt.Worker == nil || r.Attempt.State != "running" || r.Failure != nil || r.Result != nil || r.Stage == "verifying" {
		return p.project(ctx, r)
	}
	id := r.Attempt.Worker
	pod, err := p.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
	if err != nil {
		return observationSafe(err)
	}
	if identity(pod) != *id || pod.DeletionTimestamp != nil {
		return providerRecovery("active worker pod identity mismatch")
	}
	// Converter and fixture shapes differ; never validate a converter writer against the fixture Pod contract.
	if r.SchemaVersion != 1 || !p.workerMatches(pod, p.desiredWorker(r)) {
		return providerRecovery("active worker pod spec mismatch")
	}
	if pod.Status.Phase == corev1.PodFailed || pod.Status.Phase == corev1.PodSucceeded {
		// Library syncPvc only AddRateLimiteds on incomplete Complete; worker pods
		// are not watched by the library. Annotate the original PVC so handlePVC
		// does an immediate Add and Complete runs without waiting out backoff.
		if err := p.wakeLibrary(ctx, r, string(pod.UID)+"/"+string(pod.Status.Phase)); err != nil {
			return err
		}
		return p.project(ctx, r)
	}
	return p.observePodDiagnostic(ctx, cm, r, pod)
}

// ForceReconcileAnnotation bumps the original PVC so lib-volume-populator's PVC
// handler enqueues the key with workqueue.Add (not AddRateLimited).
const ForceReconcileAnnotation = state.Prefix + "force-reconcile"

// wakeLibrary sets ForceReconcileAnnotation once per wakeKey. Idempotent so
// repeated terminal observations do not fight the API or spam the queue.
func (p *Provider) wakeLibrary(ctx context.Context, r state.Record, wakeKey string) error {
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil {
		return observationSafe(err)
	}
	if string(claim.UID) != r.Request.UID {
		return providerRecovery("wake library original PVC identity mismatch")
	}
	if claim.Annotations != nil && claim.Annotations[ForceReconcileAnnotation] == wakeKey {
		return nil
	}
	copy := claim.DeepCopy()
	if copy.Annotations == nil {
		copy.Annotations = map[string]string{}
	}
	copy.Annotations[ForceReconcileAnnotation] = wakeKey
	if _, err = p.Client.CoreV1().PersistentVolumeClaims(copy.Namespace).Update(ctx, copy, metav1.UpdateOptions{}); err != nil {
		return observationSafe(err)
	}
	diag.Info("woke library population queue",
		"namespace", r.Request.Namespace,
		"name", r.Request.Name,
		"uid", r.Request.UID,
		"wakeKey", wakeKey,
	)
	return nil
}
