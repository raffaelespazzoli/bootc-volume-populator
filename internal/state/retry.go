package state

import (
	"reflect"
	"regexp"
	"time"
)

// Retry is a versioned extension; its absence preserves the retained single-attempt contract.
type Retry struct {
	OutputOwner    *PreviousAttempt  `json:"outputOwner,omitempty"`
	Version        int               `json:"version"`
	ResetImage     string            `json:"resetImage"`
	ServiceAccount string            `json:"serviceAccount"`
	Previous       *PreviousAttempt  `json:"previous,omitempty"`
	Correction     *InputObservation `json:"correction,omitempty"`
	Reset          *ResetRuntime     `json:"reset,omitempty"`
}

// PreviousAttempt retains the evidence authorizing replacement of the prior writer.
type PreviousAttempt struct {
	SchemaVersion int               `json:"schemaVersion"`
	Attempt       Attempt           `json:"attempt"`
	Input         *Input            `json:"input,omitempty"`
	Observation   *InputObservation `json:"observation,omitempty"`
	Failure       Failure           `json:"failure"`
	Cleanup       Cleanup           `json:"cleanup"`
}

// ResetRuntime identifies an output-only writer belonging to the new reservation.
type ResetRuntime struct {
	RecoveryRequired  bool       `json:"recoveryRequired,omitempty"`
	StoppedAt         string     `json:"stoppedAt,omitempty"`
	ExitCode          *int32     `json:"exitCode,omitempty"`
	Version           int        `json:"version"`
	InvocationID      string     `json:"invocationId"`
	PriorSequence     int        `json:"priorSequence"`
	PV                PVIdentity `json:"pv"`
	Mode              string     `json:"mode"`
	CreateRequestedAt string     `json:"createRequestedAt"`
	Pod               *Identity  `json:"pod,omitempty"`
	CompletedAt       string     `json:"completedAt,omitempty"`
	Removed           bool       `json:"removed"`
}

// RetryDelay is fixed policy, independent of controller restarts and configuration changes.
func RetryDelay(attempts int) time.Duration {
	if attempts <= 1 {
		return 30 * time.Second
	}
	if attempts == 2 {
		return 2 * time.Minute
	}
	return 5 * time.Minute
}

// RetryClass never guesses transient status from unstructured messages.
func RetryClass(reason string) string {
	switch reason {
	case "RegistryUnavailable", "StorageUnavailable", "WorkerInterrupted":
		return "transient"
	case "InvalidSource", "CredentialUnavailable", "CredentialRejected", "UnsupportedConfiguration", "InsufficientCapacity":
		return "user-action"
	default:
		return "intervention"
	}
}

// FailAt records one failure/deadline per reservation. Accepted output is immutable.
func (r *Record) FailAt(reason string, now time.Time) {
	if r.Result != nil || r.Phase == "succeeded" || r.Attempt != nil && r.Attempt.State == "failed" {
		return
	}
	r.Phase, r.Reason, r.Cycle.Terminal = "failed", reason, true
	if r.Attempt != nil {
		r.Attempt.State = "failed"
	}
	class := RetryClass(reason)
	r.Failure = &Failure{Stage: r.Stage, Reason: reason, RetryClass: class, ObservedAt: now.UTC().Format(time.RFC3339Nano)}
	r.Cycle.NextRetryAt = ""
	if r.Retry != nil && class == "transient" {
		if r.Cycle.AttemptsStarted <= r.Cycle.RetryLimit {
			r.Phase, r.Reason, r.Cycle.Terminal = "pending", "RetryScheduled", false
			r.Cycle.NextRetryAt = now.Add(RetryDelay(r.Cycle.AttemptsStarted)).UTC().Format(time.RFC3339Nano)
		} else {
			r.Reason = "RetryExhausted"
		}
	}
	r.Cleanup.Prime, r.Cleanup.Finalizer = "retained", "retained"
}

// Corrected compares only authorized, readable correction signals, never metadata or tag contents.
func Corrected(old, current *InputObservation) bool {
	if old == nil || current == nil || !old.Valid() || !current.Valid() || current.Source.State == "inaccessible" || current.Credential.State == "inaccessible" {
		return false
	}
	a, b := *old, *current
	if a.Credential.FingerprintKeyID != "" && b.Credential.FingerprintKeyID != "" && (a.Credential.FingerprintKeyID != b.Credential.FingerprintKeyID || a.Credential.FingerprintKeyCheck != b.Credential.FingerprintKeyCheck) {
		return false
	}
	a.ObservedAt, b.ObservedAt = "", ""
	// Only the selected default participates; explicit references override it.
	if a.Selection.Mode == "explicit" {
		a.Selection.DefaultSecretName = nil
	}
	if b.Selection.Mode == "explicit" {
		b.Selection.DefaultSecretName = nil
	}
	a.Credential.ResourceVersion, b.Credential.ResourceVersion = "", ""
	return !reflect.DeepEqual(a, b)
}

// Settled confirms provider-owned resources are gone; library storage is retained.
func (r Record) Settled() bool {
	return oneOf(r.Cleanup.Worker, "complete", "not-created") && oneOf(r.Cleanup.Scratch, "complete", "not-created") && oneOf(r.Cleanup.Credentials, "complete", "not-created")
}

// Advance reserves one fresh attempt only after cleanup and persisted eligibility.
// The caller fills the new frozen runtime invocation before saving this transition.
func (r *Record) Advance(now time.Time, correction *InputObservation, limit int) error {
	if r.Validate() != nil || r.Retry == nil || r.Retry.Reset != nil && (!r.Retry.Reset.Removed || r.Retry.Reset.CompletedAt == "" || r.Retry.Reset.RecoveryRequired) || r.Attempt == nil || r.Attempt.State != "failed" || r.Failure == nil || r.Result != nil || !r.Settled() {
		return ErrRecovery
	}
	if r.Attempt.Worker != nil && r.Attempt.WritersStoppedAt == "" && (r.Attempt.VM == nil || r.Attempt.VM.WritersStoppedAt == "") && (r.Attempt.Appliance == nil || r.Attempt.Appliance.WritersStoppedAt == "") {
		return ErrRecovery
	}
	reopen := r.Cycle.Terminal
	if reopen {
		if limit < 0 || !Corrected(r.InputObservation, correction) {
			return ErrRecovery
		}
	} else {
		eligible, e := time.Parse(time.RFC3339, r.Cycle.NextRetryAt)
		if e != nil || now.Before(eligible) || r.Cycle.AttemptsStarted > r.Cycle.RetryLimit || correction != nil {
			return ErrRecovery
		}
	}
	previous := &PreviousAttempt{SchemaVersion: r.SchemaVersion, Attempt: *r.Attempt, Input: r.Input, Observation: r.InputObservation, Failure: *r.Failure, Cleanup: r.Cleanup}
	next := *r.Retry
	if r.Attempt.Worker != nil {
		next.OutputOwner = previous
	} else if next.Reset != nil && next.Reset.Removed {
		next.OutputOwner = nil
	}
	next.Previous, next.Correction, next.Reset = previous, correction, nil
	r.Retry = &next
	if reopen {
		r.Cycle = Cycle{Number: r.Cycle.Number + 1, RetryLimit: limit}
	}
	r.Cycle.NextRetryAt = ""
	r.Cycle.Terminal = false
	r.Cycle.AttemptsStarted++
	r.Attempt = &Attempt{Sequence: r.NextAttemptSequence, Ordinal: r.Cycle.AttemptsStarted, State: "reserved", StartedAt: now.UTC().Format(time.RFC3339Nano)}
	r.NextAttemptSequence++
	r.Input, r.InputObservation, r.Failure = nil, nil, nil
	r.Phase, r.Stage, r.Reason = "in-progress", "preflight", "Provisioning"
	r.Cleanup = Cleanup{Worker: "not-created", Credentials: "not-created", Scratch: "not-created", Prime: "pending", Finalizer: "pending"}
	return nil
}

func (r Record) validateRetry() error {
	if r.Retry == nil {
		if r.Cycle.Number != 1 || r.Cycle.RetryLimit != 0 || r.Cycle.NextRetryAt != "" || r.Cycle.AttemptsStarted > 1 || r.Attempt != nil && (r.Attempt.Sequence != 1 || r.Attempt.WritersStoppedAt != "") {
			return ErrRecovery
		}
		return nil
	}
	x := r.Retry
	if x.Version != 1 || !regexp.MustCompile(`^.+@sha256:[0-9a-f]{64}$`).MatchString(x.ResetImage) || x.ServiceAccount == "" || r.Cycle.Number < 1 || r.Cycle.RetryLimit < 0 || r.Cycle.AttemptsStarted < 0 || r.Cycle.AttemptsStarted-1 > r.Cycle.RetryLimit {
		return ErrRecovery
	}
	if r.Cycle.NextRetryAt != "" && (!validTime(r.Cycle.NextRetryAt) || r.Cycle.Terminal || r.Phase != "pending" || r.Attempt == nil || r.Attempt.State != "failed" || r.Failure == nil || r.Failure.RetryClass != "transient" || r.Cycle.AttemptsStarted > r.Cycle.RetryLimit) {
		return ErrRecovery
	}
	if r.Attempt != nil && r.Attempt.State == "failed" {
		if r.Failure == nil || !validTime(r.Failure.ObservedAt) || r.Failure.RetryClass != RetryClass(r.Failure.Reason) || !oneOf(r.Phase, "pending", "failed") {
			return ErrRecovery
		}
		if r.Phase == "pending" && r.Cycle.NextRetryAt == "" {
			return ErrRecovery
		}
		if r.Cycle.NextRetryAt != "" {
			at, _ := time.Parse(time.RFC3339, r.Failure.ObservedAt)
			if r.Cycle.NextRetryAt != at.Add(RetryDelay(r.Cycle.AttemptsStarted)).UTC().Format(time.RFC3339Nano) {
				return ErrRecovery
			}
		}
	}
	if x.Correction != nil && !x.Correction.Valid() {
		return ErrRecovery
	}
	if x.Previous != nil {
		a := x.Previous
		if r.Attempt == nil || a.Attempt.Sequence != r.Attempt.Sequence-1 || a.Attempt.State != "failed" || !validTime(a.Failure.ObservedAt) || !oneOf(a.Cleanup.Worker, "complete", "not-created") || !oneOf(a.Cleanup.Scratch, "complete", "not-created") || !oneOf(a.Cleanup.Credentials, "complete", "not-created") {
			return ErrRecovery
		}
	} else if r.Attempt != nil && r.Attempt.Sequence != 1 {
		return ErrRecovery
	}
	if owner := x.OutputOwner; owner != nil {
		if r.Attempt == nil || owner.Attempt.Sequence >= r.Attempt.Sequence || owner.Attempt.Worker == nil || owner.Attempt.State != "failed" || !oneOf(owner.Cleanup.Worker, "complete", "not-created") || !oneOf(owner.Cleanup.Scratch, "complete", "not-created") || !oneOf(owner.Cleanup.Credentials, "complete", "not-created") || owner.Attempt.WritersStoppedAt == "" && (owner.Attempt.VM == nil || owner.Attempt.VM.WritersStoppedAt == "") && (owner.Attempt.Appliance == nil || owner.Attempt.Appliance.WritersStoppedAt == "") {
			return ErrRecovery
		}
	}
	if z := x.Reset; z != nil {
		if x.OutputOwner == nil || r.Attempt == nil || z.Version != 1 || z.InvocationID == "" || z.PriorSequence != x.OutputOwner.Attempt.Sequence || z.PV.Name == "" || z.PV.UID == "" || r.Prime.PV == nil || z.PV != *r.Prime.PV || !oneOf(z.Mode, "Block", "Filesystem") || !validTime(z.CreateRequestedAt) || z.Pod != nil && (!validID(*z.Pod) || z.Pod.Namespace != r.Prime.Namespace) || z.CompletedAt != "" && (z.Pod == nil || !validTime(z.CompletedAt)) || z.Removed && z.StoppedAt == "" || z.StoppedAt != "" && (z.Pod == nil || !validTime(z.StoppedAt) || z.ExitCode == nil) || z.CompletedAt != "" && (z.StoppedAt == "" || z.ExitCode == nil || *z.ExitCode != 0) {
			return ErrRecovery
		}
	}
	return nil
}
