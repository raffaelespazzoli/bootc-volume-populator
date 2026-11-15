package provider

import (
	"context"
	"errors"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var errVMObservation = errors.New("VMObservationUnavailable")

// vmSafe keeps transient API failures distinct from validated contradictions,
// while preventing raw API diagnostics from reaching tenant events.
func vmSafe(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, state.ErrRecovery) || apierrors.IsNotFound(err) {
		return state.ErrRecovery
	}
	return errVMObservation
}

// recoverVMResources is read-only discovery followed by durable UID adoption.
// Each accepted identity is saved before the next fallible discovery. An absent
// resource is never recreated here and a recorded UID can never be replaced.
func (p *Provider) recoverVMResources(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, error) {
	save := func() error {
		if _, err := p.Store.Save(ctx, cm, r); err != nil {
			return vmSafe(err)
		}
		var err error
		cm, r, err = p.Store.Load(ctx, r.Request)
		return vmSafe(err)
	}
	if r.Input != nil && r.Input.Credential.Mode == "explicit" {
		secret, err := p.Client.CoreV1().Secrets(p.Store.Namespace).Get(ctx, p.copyName(r), metav1.GetOptions{})
		if err != nil && !apierrors.IsNotFound(err) {
			return cm, r, vmSafe(err)
		}
		if err == nil {
			id := identity(secret)
			if !p.copyMatches(secret, r) || r.Attempt.CredentialCopy != nil && id != *r.Attempt.CredentialCopy {
				return cm, r, state.ErrRecovery
			}
			if r.Attempt.CredentialCopy == nil {
				r.Attempt.CredentialCopy = &id
				r.Cleanup.Credentials = "pending"
				if err = save(); err != nil {
					return cm, r, err
				}
			}
		}
	}
	desiredScratch := p.scratch(r)
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Get(ctx, desiredScratch.Name, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return cm, r, vmSafe(err)
	}
	if err == nil {
		id := identity(claim)
		if r.Input == nil || claim.UID == "" || !p.scratchMatches(claim, desiredScratch) || r.Attempt.Scratch != nil && id != *r.Attempt.Scratch {
			return cm, r, state.ErrRecovery
		}
		if r.Attempt.Scratch == nil {
			r.Attempt.Scratch = &id
			r.Cleanup.Scratch = "pending"
			if err = save(); err != nil {
				return cm, r, err
			}
		}
	}
	payloadName := state.Name("payload", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	payload, err := p.Client.CoreV1().Secrets(p.Store.Namespace).Get(ctx, payloadName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return cm, r, vmSafe(err)
	}
	if err == nil {
		desired, e := worker.VMPayload(r)
		id := identity(payload)
		if e != nil || payload.UID == "" || !worker.PayloadSecretMatches(payload, desired) || r.Attempt.VM.PayloadSecret != nil && id != *r.Attempt.VM.PayloadSecret {
			return cm, r, state.ErrRecovery
		}
		if r.Attempt.VM.PayloadSecret == nil {
			r.Attempt.VM.PayloadSecret = &id
			if err = save(); err != nil {
				return cm, r, err
			}
		}
	}
	verifierName := state.Name("verifier", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	pod, err := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, verifierName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return cm, r, vmSafe(err)
	}
	if err == nil {
		id := identity(pod)
		if r.Attempt.Scratch == nil || r.Attempt.VM.WritersStoppedAt == "" || pod.UID == "" || !verifierMatches(pod, worker.Verifier(r)) || r.Attempt.VM.Verifier != nil && id != *r.Attempt.VM.Verifier {
			return cm, r, state.ErrRecovery
		}
		if r.Attempt.VM.Verifier == nil {
			r.Attempt.VM.Verifier = &id
			if err = save(); err != nil {
				return cm, r, err
			}
		}
	}
	return cm, r, nil
}

// expireVM bounds guest startup as well as conversion using immutable create
// intent. Failure cannot authorize a replacement writer or absence-only cleanup.
func (p *Provider) expireVM(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (bool, error) {
	if r.Attempt == nil || r.Attempt.VM == nil || r.Result != nil || r.Phase == "failed" {
		return false, nil
	}
	v := r.Attempt.VM
	if v.CreateRequestedAt == "" {
		return false, nil
	}
	startedAt, seconds, reason := v.CreateRequestedAt, v.Invocation.DeadlineSeconds, "ConversionFailed"
	if v.WritersStoppedAt != "" {
		startedAt = v.WritersStoppedAt
		seconds = int(*worker.Verifier(r).Spec.ActiveDeadlineSeconds)
		reason = "OutputVerificationFailed"
	}
	start, err := time.Parse(time.RFC3339, startedAt)
	if err != nil {
		return false, state.ErrRecovery
	}
	if time.Now().Before(start.Add(time.Duration(seconds) * time.Second)) {
		return false, nil
	}
	r.FailAt(reason, p.now())
	if _, err = p.Store.Save(ctx, cm, r); err != nil {
		return true, vmSafe(err)
	}
	cm, r, err = p.Store.Load(ctx, r.Request)
	if err != nil {
		return true, vmSafe(err)
	}
	projectionErr := p.project(ctx, r)
	cleanupErr := p.cleanupVM(ctx, cm, r)
	return true, errors.Join(errors.New(reason), projectionErr, cleanupErr)
}

// reportVMError persists a diagnostic only, preserving accepted inputs, attempt
// state and completion authority. Ordinary observer projection cannot erase it.
func (p *Provider) reportVMError(ctx context.Context, r state.Record, cause error) error {
	if !errors.Is(cause, state.ErrRecovery) || r.Result != nil || r.Phase == "succeeded" {
		return cause
	}
	cm, latest, err := p.Store.Load(ctx, r.Request)
	if err != nil {
		return errors.Join(cause, vmSafe(err))
	}
	if latest.Result != nil || latest.Phase == "succeeded" {
		return cause
	}
	if latest.Phase != "failed" {
		latest.Reason = "StateRecoveryRequired"
		if _, err = p.Store.Save(ctx, cm, latest); err != nil {
			return errors.Join(cause, vmSafe(err))
		}
	}
	return errors.Join(cause, p.project(ctx, latest))
}
