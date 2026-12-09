package provider

import (
	"context"
	"reflect"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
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
	name := state.Name("scratch", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	size := resource.NewQuantity(storage.ScratchBytes, resource.BinarySI)
	return &corev1.PersistentVolumeClaim{ObjectMeta: worker.Metadata(r, p.Store.Namespace, name, "scratch"), Spec: corev1.PersistentVolumeClaimSpec{AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, StorageClassName: &class, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: *size}}}}
}

// recoverResources closes create-response/record-write gaps before any deletion.
// Deterministic names locate candidates; full spec/ownership checks authorize adoption.
func (p *Provider) recoverResources(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, error) {
	original, err := state.Decode([]byte(cm.Data["request.json"]))
	if err != nil {
		return cm, r, diag.Error(err, "recover resources record decode failed")
	}
	workerName := state.Name("worker", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	pod, err := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, workerName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return cm, r, diag.Error(err, "recover resources worker pod read failed")
	}
	if apierrors.IsNotFound(err) {
		if r.Attempt.Worker != nil && r.Attempt.WritersStoppedAt == "" {
			return cm, r, providerRecovery("worker pod missing while writers not stopped")
		}
		r.Cleanup.Worker = "complete"
	} else {
		if r.Input == nil || pod.UID == "" || r.Attempt.Worker != nil && identity(pod) != *r.Attempt.Worker {
			return cm, r, providerRecovery("worker pod missing while writers not stopped")
		}
		if r.Attempt.Invocation == nil {
			// A legacy verified record may adopt only its already-recorded successful pod.
			if r.Result == nil || r.Attempt.Worker == nil || len(pod.Spec.Containers) != 1 {
				return cm, r, providerRecovery("worker pod missing while writers not stopped")
			}
			r.Attempt.Invocation = &state.Invocation{Image: pod.Spec.Containers[0].Image, ServiceAccount: pod.Spec.ServiceAccountName, StorageClass: p.StorageClass}
		}
		expectedRecord := r
		copyAttempt := *r.Attempt
		expectedRecord.Attempt = &copyAttempt
		if expectedRecord.Attempt.Scratch == nil {
			expectedRecord.Attempt.Scratch = &state.Identity{Namespace: p.Store.Namespace, Name: p.scratch(r).Name}
		}
		if !p.workerMatches(pod, p.desiredWorker(expectedRecord)) {
			return cm, r, providerRecovery("worker pod missing while writers not stopped")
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
			return cm, r, diag.Error(e, "recover resources scratch PVC read failed")
		}
		if apierrors.IsNotFound(e) {
			r.Cleanup.Scratch = "complete"
		} else {
			if r.Input == nil || scratch.UID == "" || !p.scratchMatches(scratch, desired) {
				return cm, r, providerRecovery("worker pod missing while writers not stopped")
			}
			id := identity(scratch)
			r.Attempt.Scratch = &id
			r.Cleanup.Scratch = "pending"
		}
	}
	if !reflect.DeepEqual(original, r) {
		// Recovery must not fail closed on tenant projection; ownership binding is already validated.
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, diag.Error(err, "recover resources persist failed")
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return cm, r, diag.Error(err, "recover resources reload failed")
		}
		if e := p.project(ctx, r); e != nil {
			_ = diag.Error(e, "recover resources tenant projection failed")
		}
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
