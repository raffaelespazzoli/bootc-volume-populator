package provider

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// reconcileCleanup keeps provider completion separate from library obligations.
func (p *Provider) reconcileCleanup(ctx context.Context, cm *corev1.ConfigMap, r state.Record, abandoned bool) error {
	cleanupErr := p.cleanup(ctx, cm, r)
	cm, r, err := p.Store.Load(ctx, r.Request)
	if err != nil {
		return diag.Error(err, "reconcile cleanup reload failed")
	}
	var diagnostic *state.CleanupDiagnostic
	set := func(reason string, id *state.Identity) {
		diagnostic = &state.CleanupDiagnostic{Version: 1, Reason: reason, Resource: id, ObservedAt: p.now().UTC().Format(time.RFC3339)}
	}
	if cleanupErr != nil {
		if errors.Is(cleanupErr, state.ErrRecovery) {
			set("WriterCessationRequired", nil)
		} else {
			set("CleanupPending", nil)
		}
	}
	if cleanupErr != nil {
		if mismatch := p.cleanupIdentityMismatch(ctx, r); mismatch != nil {
			set("ResourceIdentityMismatch", mismatch)
		}
	}
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return errors.Join(cleanupErr, diag.Error(err, "reconcile cleanup original PVC read failed"))
	}
	missing := apierrors.IsNotFound(err) || err == nil && string(claim.UID) != r.Request.UID
	r.Cleanup.Finalizer = "complete"
	if !missing {
		for _, f := range claim.Finalizers {
			if f == state.Prefix+"populate-target-protection" {
				r.Cleanup.Finalizer = "retained"
				if diagnostic == nil {
					set("LibraryFinalizerRetained", &r.Request)
				}
			}
		}
	}
	// PVs bound to a still-existing successful original are the intended output,
	// not cleanup obligations. Retirement after original deletion checks them.
	prime, e := p.Client.CoreV1().PersistentVolumeClaims(r.Prime.Namespace).Get(ctx, r.Prime.Name, metav1.GetOptions{})
	if e != nil && !apierrors.IsNotFound(e) {
		return errors.Join(cleanupErr, diag.Error(e, "reconcile cleanup prime PVC read failed"))
	}
	if apierrors.IsNotFound(e) {
		r.Cleanup.Prime = "complete"
	} else {
		r.Cleanup.Prime = "retained"
		if identity(prime) == r.Prime.Identity && r.Prime.PV == nil && prime.Spec.VolumeName != "" {
			pv, e := p.Client.CoreV1().PersistentVolumes().Get(ctx, prime.Spec.VolumeName, metav1.GetOptions{})
			if e != nil && !apierrors.IsNotFound(e) {
				return errors.Join(cleanupErr, diag.Error(e, "reconcile cleanup prime PV read failed"))
			}
			if e == nil && pv.UID != "" && pv.Spec.ClaimRef != nil {
				c := pv.Spec.ClaimRef
				if c.Namespace == r.Prime.Namespace && c.Name == r.Prime.Name && string(c.UID) == r.Prime.UID || c.Namespace == r.Request.Namespace && c.Name == r.Request.Name && string(c.UID) == r.Request.UID {
					r.Prime.PV = &state.PVIdentity{Name: pv.Name, UID: string(pv.UID)}
				}
			}
		}
		if diagnostic == nil {
			id := identity(prime)
			if id != r.Prime.Identity {
				set("ResourceIdentityMismatch", &id)
			} else {
				set("LibraryPrimeRetained", &id)
			}
		}
	}
	if missing {
		reason, id, e := p.Store.LibraryObligation(ctx, r)
		if e != nil {
			return errors.Join(cleanupErr, diag.Error(e, "reconcile cleanup library obligation failed"))
		}
		if reason != "" {
			r.Cleanup.Prime = "retained"
			if diagnostic == nil {
				set(reason, id)
			}
		}
	}
	if missing && r.ProviderClean() && diagnostic == nil {
		if e := errors.Join(p.Store.ProviderResourcesAbsent(ctx, r), p.retirementRuntimeAbsent(ctx, r)); e != nil {
			if errors.Is(e, state.ErrRecovery) {
				set("ResourceIdentityMismatch", nil)
			} else {
				set("CleanupPending", nil)
			}
			cleanupErr = errors.Join(cleanupErr, e)
		}
	}
	if diagnostic != nil && r.CleanupDiagnostic != nil && diagnostic.Reason == r.CleanupDiagnostic.Reason && reflect.DeepEqual(diagnostic.Resource, r.CleanupDiagnostic.Resource) {
		diagnostic.ObservedAt = r.CleanupDiagnostic.ObservedAt
	}
	r.CleanupDiagnostic = diagnostic
	if _, err = p.Store.Save(ctx, cm, r); err != nil {
		return errors.Join(cleanupErr, diag.Error(err, "reconcile cleanup save failed"))
	}
	cm, r, err = p.Store.Load(ctx, r.Request)
	if err != nil {
		return errors.Join(cleanupErr, diag.Error(err, "reconcile cleanup reload failed"))
	}
	if missing && abandoned && cleanupErr == nil && r.ProviderClean() && diagnostic == nil {
		if e := p.retirementRuntimeAbsent(ctx, r); e != nil {
			return e
		}
		return p.Store.Retire(ctx, cm, r)
	}
	if missing {
		return cleanupErr
	}
	return errors.Join(cleanupErr, p.project(ctx, r))
}

// retirementRuntimeAbsent no longer queries KubeVirt. Schema 2 records are not
// driven, and fixture and appliance cleanup use Pod identity checks.
func (p *Provider) retirementRuntimeAbsent(context.Context, state.Record) error {
	return nil
}

// cleanupIdentityMismatch supplies diagnostic evidence only. It never authorizes
// deletion; missing objects and failed reads are not confirmed replacements.
func (p *Provider) cleanupIdentityMismatch(ctx context.Context, r state.Record) *state.Identity {
	if r.Attempt == nil {
		return nil
	}
	a := r.Attempt
	check := func(expected *state.Identity, actual metav1.Object, err error) *state.Identity {
		if expected != nil && err == nil && actual != nil && actual.GetUID() != "" {
			id := identity(actual)
			if id != *expected {
				return &id
			}
		}
		return nil
	}
	if id := a.Worker; id != nil && r.SchemaVersion != 2 {
		obj, e := p.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if mismatch := check(id, obj, e); mismatch != nil {
			return mismatch
		}
	}
	if id := a.Scratch; id != nil {
		obj, e := p.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if mismatch := check(id, obj, e); mismatch != nil {
			return mismatch
		}
	}
	return nil
}
