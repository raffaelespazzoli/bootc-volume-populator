package provider

import (
	"context"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// checkMeasuredStorage never waits for scratch binding: the scheduler must be
// allowed to place the worker with both claims. Bound contradictions fail closed.
func (p *Provider) checkMeasuredStorage(ctx context.Context, r state.Record) error {
	if r.StorageAdmission() == nil {
		return nil
	}
	a := r.StorageAdmission()
	if !a.Valid() || a.Profile == nil {
		return providerRecovery("storage admission profile invalid")
	}
	profile := a.Profile
	claim, e := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if e != nil {
		return diag.Error(e, "measured storage PVC read failed")
	}
	prime, e := p.Client.CoreV1().PersistentVolumeClaims(r.Prime.Namespace).Get(ctx, r.Prime.Name, metav1.GetOptions{})
	if e != nil {
		return diag.Error(e, "measured storage PVC read failed")
	}
	sc, e := p.Client.StorageV1().StorageClasses().Get(ctx, profile.OutputClass, metav1.GetOptions{})
	if e != nil {
		return diag.Error(e, "measured storage PVC read failed")
	}
	scratchClass, e := p.Client.StorageV1().StorageClasses().Get(ctx, profile.ScratchClass, metav1.GetOptions{})
	if e != nil {
		return diag.Error(e, "measured storage PVC read failed")
	}
	if identity(claim) != r.Request || identity(prime) != r.Prime.Identity || !profile.ClaimsMatch(claim, prime, sc) || !storage.ScratchClassMatches(scratchClass, profile.ScratchClass) || !storage.ProvisionerAllowed(scratchClass.Provisioner, profile.AllowedProvisioners) || string(scratchClass.UID) != profile.ScratchClassUID {
		return providerRecovery("measured storage profile does not match live claims")
	}
	if err := p.measuredPV(ctx, prime, profile.OutputBytes, profile.OutputMode, profile.AllowedProvisioners, a.Version == 2); err != nil {
		return err
	}
	if r.Attempt.Scratch != nil {
		scratch, e := p.Client.CoreV1().PersistentVolumeClaims(r.Attempt.Scratch.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{})
		if e != nil {
			return diag.Error(e, "measured storage scratch PVC read failed")
		}
		if identity(scratch) != *r.Attempt.Scratch || !p.scratchMatches(scratch, p.scratch(r)) {
			return providerRecovery("measured storage scratch PVC identity mismatch")
		}
		if err := p.measuredPV(ctx, scratch, profile.ScratchBytes, corev1.PersistentVolumeBlock, profile.AllowedProvisioners, a.Version == 2); err != nil {
			return err
		}
	}
	return nil
}

func (p *Provider) measuredPV(ctx context.Context, claim *corev1.PersistentVolumeClaim, bytes int64, mode corev1.PersistentVolumeMode, allow []string, dynamic ...bool) error {
	if claim.Spec.VolumeName == "" {
		return nil
	}
	pv, e := p.Client.CoreV1().PersistentVolumes().Get(ctx, claim.Spec.VolumeName, metav1.GetOptions{})
	if e != nil {
		return diag.Error(e, "measured storage PV read failed")
	}
	actualMode := corev1.PersistentVolumeFilesystem
	if pv.Spec.VolumeMode != nil {
		actualMode = *pv.Spec.VolumeMode
	}
	size := pv.Spec.Capacity[corev1.ResourceStorage]
	if pv.UID == "" || pv.Spec.CSI == nil || !storage.ProvisionerAllowed(pv.Spec.CSI.Driver, allow) || pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != claim.UID || pv.Spec.ClaimRef.Namespace != claim.Namespace || pv.Spec.ClaimRef.Name != claim.Name || claim.Spec.StorageClassName == nil || pv.Spec.StorageClassName != *claim.Spec.StorageClassName || actualMode != mode || (size.Cmp(*resource.NewQuantity(bytes, resource.BinarySI)) < 0 || mode == corev1.PersistentVolumeBlock && !(len(dynamic) > 0 && dynamic[0]) && size.Cmp(*resource.NewQuantity(bytes, resource.BinarySI)) != 0) || len(pv.Spec.MountOptions) > 0 || pv.Spec.NodeAffinity != nil && pv.Spec.NodeAffinity.Required != nil && len(pv.Spec.NodeAffinity.Required.NodeSelectorTerms) > 0 {
		return providerRecovery("measured PV does not match stored profile")
	}
	return nil
}
