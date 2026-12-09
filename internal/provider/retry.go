package provider

import (
	"context"
	"errors"
	"time"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var sourceResource = schema.GroupVersionResource{Group: "bootc-volume-populator.redhat-cop.com", Version: "v1alpha1", Resource: "bootcimages"}

// liveParams reads only the referenced source; watch payloads are never authority.
func (p *Provider) liveParams(ctx context.Context, claim, prime *corev1.PersistentVolumeClaim) (machinery.PopulatorParams, error) {
	params := machinery.PopulatorParams{Pvc: claim, PvcPrime: prime}
	client := p.Dynamic
	if client == nil || claim.Spec.DataSourceRef == nil || claim.Spec.DataSourceRef.Name == "" || claim.Spec.DataSourceRef.Kind != "BootcImage" || claim.Spec.DataSourceRef.APIGroup == nil || *claim.Spec.DataSourceRef.APIGroup != sourceResource.Group || claim.Spec.DataSourceRef.Namespace != nil && *claim.Spec.DataSourceRef.Namespace != claim.Namespace {
		return params, providerRecovery("live params datasource reference invalid")
	}
	obj, e := client.Resource(sourceResource).Namespace(claim.Namespace).Get(ctx, claim.Spec.DataSourceRef.Name, metav1.GetOptions{})
	if e != nil && !apierrors.IsNotFound(e) {
		_ = diag.Error(e, "live params BootcImage read failed", "namespace", claim.Namespace, "name", claim.Spec.DataSourceRef.Name)
		return params, state.ErrRecovery
	}
	params.Unstructured = obj
	if claim.Spec.StorageClassName != nil {
		params.StorageClass, e = p.Client.StorageV1().StorageClasses().Get(ctx, *claim.Spec.StorageClassName, metav1.GetOptions{})
		if e != nil {
			_ = diag.Error(e, "live params storage class read failed", "name", *claim.Spec.StorageClassName)
			return params, state.ErrRecovery
		}
	}
	return params, nil
}

func (p *Provider) retryAttempt(ctx context.Context, cm *corev1.ConfigMap, r state.Record, claim, prime *corev1.PersistentVolumeClaim, params machinery.PopulatorParams) (bool, error) {
	if r.Retry == nil {
		if e := p.project(ctx, r); e != nil {
			_ = diag.Error(e, "retry attempt projection failed")
		}
		return false, nil
	}
	if r.Result != nil || claim.Spec.VolumeName != "" || claim.Status.Phase == corev1.ClaimBound {
		return false, providerRecovery("retry attempt claim already bound")
	}
	// Cleanup precedes reservation, so API errors and cessation waits spend no budget.
	if e := p.cleanup(ctx, cm, r); e != nil {
		return false, e
	}
	var e error
	cm, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		return false, safe(e)
	}
	var correction *state.InputObservation
	if r.Cycle.Terminal {
		params, e = p.liveParams(ctx, claim, prime)
		if e != nil {
			return false, e
		}
		observed := r
		observed.Input = nil
		observed.InputObservation = nil
		if params.Unstructured == nil {
			if r.InputObservation == nil {
				return false, nil
			}
			o := *r.InputObservation
			o.Source.State = "missing"
			o.Source.UID = ""
			o.Source.Image = ""
			o.ObservedAt = p.now().UTC().Format(time.RFC3339)
			observed.InputObservation = &o
		} else {
			var input api.BootcImage
			if runtime.DefaultUnstructuredConverter.FromUnstructured(params.Unstructured.Object, &input) != nil {
				return false, providerRecovery("retry attempt BootcImage decode failed")
			}
			_, e = p.observeInput(ctx, &observed, input, false)
			if errors.Is(e, errCredentialRead) || errors.Is(e, state.ErrRecovery) {
				if e != nil {
					_ = diag.Error(e, "retry attempt input observation failed")
				}
				return false, state.ErrRecovery
			}
		}
		if !state.Corrected(r.InputObservation, observed.InputObservation) {
			return false, p.project(ctx, r)
		}
		correction = observed.InputObservation
	} else {
		at, e := time.Parse(time.RFC3339, r.Cycle.NextRetryAt)
		if e != nil {
			_ = diag.Error(e, "retry attempt next-retry-at parse failed", "nextRetryAt", r.Cycle.NextRetryAt)
			return false, state.ErrRecovery
		}
		if p.now().Before(at) {
			return false, p.project(ctx, r)
		}
	}
	if e = r.Advance(p.now(), correction, p.RetryLimit); e != nil {
		return false, e
	}
	if e = p.selectInvocation(&r, claim, prime, params); e != nil {
		return false, e
	}
	if e = p.freezeTrust(ctx, &r); e != nil {
		return false, e
	}
	if _, _, e = p.persist(ctx, cm, r); e != nil {
		return false, e
	}
	return true, nil
}
