package provider

import (
	"context"
	"reflect"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (p *Provider) scratch(r state.Record) *corev1.PersistentVolumeClaim {
	class := p.StorageClass
	if r.Attempt.Invocation != nil {
		class = r.Attempt.Invocation.StorageClass
	}
	if r.Attempt.VM != nil {
		class = r.Attempt.VM.Invocation.StorageClass
		if a := r.Attempt.VM.Invocation.Storage; a != nil && a.Profile != nil {
			class = a.Profile.ScratchClass
		}
	}
	name := state.Name("scratch", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: worker.Metadata(r, p.Store.Namespace, name, "scratch"), Spec: corev1.PersistentVolumeClaimSpec{AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, StorageClassName: &class, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}}}}
	if r.Attempt.VM != nil {
		mode := corev1.PersistentVolumeBlock
		claim.Spec.VolumeMode = &mode
		claim.Spec.Resources.Requests[corev1.ResourceStorage] = *resource.NewQuantity(r.Attempt.VM.Invocation.ScratchBytes, resource.BinarySI)
		claim.Annotations[state.Prefix+"invocation-id"] = r.Attempt.VM.InvocationID
		if a := r.Attempt.VM.Invocation.Storage; a != nil && a.Profile != nil && a.Profile.SelectedNode != "" {
			claim.Annotations[storage.SelectedNode] = a.Profile.SelectedNode
		}
	}
	if r.Attempt.Appliance != nil && r.StorageAdmission() != nil && r.StorageAdmission().Profile != nil {
		profile := r.StorageAdmission().Profile
		claim.Spec.StorageClassName = &profile.ScratchClass
		mode := corev1.PersistentVolumeBlock
		claim.Spec.VolumeMode = &mode
		claim.Spec.Resources.Requests[corev1.ResourceStorage] = *resource.NewQuantity(profile.ScratchBytes, resource.BinarySI)
		claim.Annotations[state.Prefix+"invocation-id"] = r.Attempt.Appliance.InvocationID
		if profile.SelectedNode != "" {
			claim.Annotations[storage.SelectedNode] = profile.SelectedNode
		}
	}
	return claim
}

// recoverResources closes create-response/record-write gaps before any deletion.
// Deterministic names locate candidates; full spec/ownership checks authorize adoption.
func (p *Provider) recoverResources(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, error) {
	original, err := state.Decode([]byte(cm.Data["request.json"]))
	if err != nil {
		return cm, r, err
	}
	if r.Input != nil && r.Input.Credential.Mode == "explicit" && r.Attempt.CredentialCopy == nil && r.Cleanup.Credentials != "complete" {
		secret, e := p.Client.CoreV1().Secrets(p.Store.Namespace).Get(ctx, p.copyName(r), metav1.GetOptions{})
		if apierrors.IsNotFound(e) {
			r.Cleanup.Credentials = "complete"
		} else if e != nil {
			return cm, r, e
		} else {
			if !p.copyMatches(secret, r) {
				return cm, r, state.ErrRecovery
			}
			id := identity(secret)
			r.Attempt.CredentialCopy = &id
			r.Cleanup.Credentials = "pending"
		}
	}
	workerName := state.Name("worker", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	pod, err := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, workerName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return cm, r, err
	}
	if apierrors.IsNotFound(err) {
		if r.Attempt.Worker != nil && r.Attempt.WritersStoppedAt == "" {
			return cm, r, state.ErrRecovery
		}
		r.Cleanup.Worker = "complete"
	} else {
		if r.Input == nil || pod.UID == "" || r.Attempt.Worker != nil && identity(pod) != *r.Attempt.Worker {
			return cm, r, state.ErrRecovery
		}
		if r.Attempt.Invocation == nil {
			// A legacy verified record may adopt only its already-recorded successful pod.
			if r.Result == nil || r.Attempt.Worker == nil || len(pod.Spec.Containers) != 1 {
				return cm, r, state.ErrRecovery
			}
			r.Attempt.Invocation = &state.Invocation{Image: pod.Spec.Containers[0].Image, ServiceAccount: pod.Spec.ServiceAccountName, StorageClass: p.StorageClass}
		}
		expectedRecord := r
		copyAttempt := *r.Attempt
		expectedRecord.Attempt = &copyAttempt
		if expectedRecord.Attempt.Scratch == nil {
			expectedRecord.Attempt.Scratch = &state.Identity{Namespace: p.Store.Namespace, Name: p.scratch(r).Name}
		}
		if !worker.Matches(pod, worker.Pod(expectedRecord, "", "")) {
			return cm, r, state.ErrRecovery
		}
		if r.Attempt.Worker == nil {
			id := identity(pod)
			r.Attempt.Worker = &id
			r.Cleanup.Worker = "pending"
		}
	}
	if r.Attempt.Scratch == nil && r.Cleanup.Scratch != "complete" {
		desired := p.scratch(r)
		scratch, e := p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
		if e != nil && !apierrors.IsNotFound(e) {
			return cm, r, e
		}
		if apierrors.IsNotFound(e) {
			r.Cleanup.Scratch = "complete"
		} else {
			if r.Input == nil || scratch.UID == "" || !p.scratchMatches(scratch, desired) {
				return cm, r, state.ErrRecovery
			}
			id := identity(scratch)
			r.Attempt.Scratch = &id
			r.Cleanup.Scratch = "pending"
		}
	}
	if !reflect.DeepEqual(original, r) {
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, err
		}
		return p.Store.Load(ctx, r.Request)
	}
	return cm, r, nil
}

func (p *Provider) diagnoseRecord(ctx context.Context, cm *corev1.ConfigMap) error {
	request, err := p.Store.DiagnosticRequest(cm)
	if err != nil {
		return nil
	}
	// project re-fetches the original and checks its immutable UID; this synthetic
	// projection never enters Store.Save and cannot authorize any resource operation.
	return p.project(ctx, state.Record{Request: request, Phase: "failed", Stage: "preflight", Reason: "StateRecoveryRequired", Cleanup: state.Cleanup{Prime: "retained", Finalizer: "retained"}})
}
