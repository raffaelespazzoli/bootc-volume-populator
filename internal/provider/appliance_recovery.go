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
	"k8s.io/apimachinery/pkg/types"
)

func (p *Provider) recoverApplianceResources(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, error) {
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
	payloadName := state.Name("configuration", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	payload, err := p.Client.CoreV1().ConfigMaps(p.Store.Namespace).Get(ctx, payloadName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return cm, r, vmSafe(err)
	}
	if err == nil {
		desired, e := worker.ApplianceConfig(r)
		id := identity(payload)
		if e != nil || payload.UID == "" || !worker.ApplianceConfigMatches(payload, desired) || r.Attempt.Appliance.ConfigMap != nil && id != *r.Attempt.Appliance.ConfigMap {
			return cm, r, state.ErrRecovery
		}
		if r.Attempt.Appliance.ConfigMap == nil {
			r.Attempt.Appliance.ConfigMap = &id
			if err = save(); err != nil {
				return cm, r, err
			}
		}
	}
	if r.Attempt.Appliance.CreateRequestedAt != "" {
		wanted, e := worker.AppliancePod(r)
		if e != nil {
			return cm, r, e
		}
		pod, e := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, wanted.Name, metav1.GetOptions{})
		if apierrors.IsNotFound(e) && r.Attempt.Appliance.WritersStoppedAt != "" {
			pod = nil
		} else if e != nil {
			return cm, r, vmSafe(e)
		}
		if pod != nil {
			id := identity(pod)
			if id.UID == "" || !applianceMatches(pod, wanted) || !appliancePlacementMatches(r, pod.Spec.NodeName) || r.Attempt.Worker != nil && id != *r.Attempt.Worker {
				return cm, r, state.ErrRecovery
			}
			if r.Attempt.Worker == nil {
				if !hasWriterFinalizer(pod) {
					return cm, r, state.ErrRecovery
				}
				r.Attempt.Worker = &id
				r.Cleanup.Worker = "pending"
				if e = save(); e != nil {
					return cm, r, e
				}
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
		if r.Attempt.Scratch == nil || r.Attempt.Appliance.WritersStoppedAt == "" || pod.UID == "" || !applianceVerifierMatches(pod, worker.ApplianceVerifier(r)) || r.Attempt.Appliance.Verifier != nil && id != *r.Attempt.Appliance.Verifier {
			return cm, r, state.ErrRecovery
		}
		if r.Attempt.Appliance.Verifier == nil {
			r.Attempt.Appliance.Verifier = &id
			if err = save(); err != nil {
				return cm, r, err
			}
		}
	}
	return cm, r, nil
}

func (p *Provider) cleanupAppliance(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if r.Attempt == nil || r.Attempt.Appliance == nil {
		return state.ErrRecovery
	}
	if r.Cleanup.Worker == "complete" && r.Cleanup.Scratch == "complete" && (r.Cleanup.Credentials == "complete" || r.Cleanup.Credentials == "not-created") {
		return nil
	}
	var e error
	cm, r, e = p.recoverApplianceResources(ctx, cm, r)
	if e != nil {
		return e
	}
	a := r.Attempt.Appliance
	if r.Attempt.Worker != nil && a.WritersStoppedAt == "" {
		var stopped bool
		cm, r, stopped, e = p.observeAppliance(ctx, cm, r)
		if e != nil {
			return e
		}
		a = r.Attempt.Appliance
		if !stopped {
			if a.StopRequestedAt == "" {
				a.StopRequestedAt = time.Now().UTC().Format(time.RFC3339)
				if _, e = p.Store.Save(ctx, cm, r); e != nil {
					return vmSafe(e)
				}
				cm, r, e = p.Store.Load(ctx, r.Request)
				if e != nil {
					return vmSafe(e)
				}
			}
			pod, e := p.Client.CoreV1().Pods(r.Attempt.Worker.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
			if e != nil {
				return vmSafe(e)
			}
			wanted, e := worker.AppliancePod(r)
			if e != nil || identity(pod) != *r.Attempt.Worker || !applianceMatches(pod, wanted) || !hasWriterFinalizer(pod) {
				return state.ErrRecovery
			}
			if pod.DeletionTimestamp == nil {
				uid, rv := pod.UID, pod.ResourceVersion
				e = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}})
				if e != nil {
					return vmSafe(e)
				}
			}
			return errors.New("CleanupPending")
		}
	}
	// Readers must also cease before credential/scratch deletion.
	for _, id := range []*state.Identity{a.Verifier, r.Attempt.Worker} {
		if id == nil {
			continue
		}
		pod, e := p.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if apierrors.IsNotFound(e) {
			continue
		}
		if e != nil {
			return vmSafe(e)
		}
		if identity(pod) != *id {
			return state.ErrRecovery
		}
		if id == a.Verifier {
			if !applianceVerifierMatches(pod, worker.ApplianceVerifier(r)) {
				return state.ErrRecovery
			}
		} else {
			wanted, e := worker.AppliancePod(r)
			if e != nil || !applianceMatches(pod, wanted) || a.WritersStoppedAt == "" {
				return state.ErrRecovery
			}
		}
		terminal := pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
		unscheduledReader := id == a.Verifier && pod.Status.Phase == corev1.PodPending && pod.Spec.NodeName == "" && pod.Status.StartTime == nil && len(pod.Status.ContainerStatuses) == 0
		if !terminal && !unscheduledReader {
			return errors.New("CleanupPending")
		}
		if id == r.Attempt.Worker && hasWriterFinalizer(pod) {
			copy := pod.DeepCopy()
			copy.Finalizers = nil
			for _, f := range pod.Finalizers {
				if f != worker.WriterFinalizer {
					copy.Finalizers = append(copy.Finalizers, f)
				}
			}
			pod, e = p.Client.CoreV1().Pods(id.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
			if e != nil {
				return vmSafe(e)
			}
		}
		uid, rv := types.UID(id.UID), pod.ResourceVersion
		e = p.Client.CoreV1().Pods(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}})
		if e != nil && !apierrors.IsNotFound(e) {
			return vmSafe(e)
		}
		return errors.New("CleanupPending")
	}
	if a.ConfigMap != nil {
		id := a.ConfigMap
		obj, e := p.Client.CoreV1().ConfigMaps(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if e != nil && !apierrors.IsNotFound(e) {
			return vmSafe(e)
		}
		if e == nil {
			wanted, e := worker.ApplianceConfig(r)
			if e != nil || identity(obj) != *id || !worker.ApplianceConfigMatches(obj, wanted) {
				return state.ErrRecovery
			}
			uid, rv := obj.UID, obj.ResourceVersion
			if e = p.Client.CoreV1().ConfigMaps(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); e != nil {
				return vmSafe(e)
			}
			return errors.New("CleanupPending")
		}
	}
	r.Cleanup.Worker = "complete"
	if r.Attempt.CredentialCopy != nil {
		id := r.Attempt.CredentialCopy
		obj, e := p.Client.CoreV1().Secrets(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if e != nil && !apierrors.IsNotFound(e) {
			return vmSafe(e)
		}
		if e == nil {
			if identity(obj) != *id || !p.copyMatches(obj, r) {
				return state.ErrRecovery
			}
			uid, rv := obj.UID, obj.ResourceVersion
			if e = p.Client.CoreV1().Secrets(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); e != nil {
				return vmSafe(e)
			}
			return errors.New("CleanupPending")
		}
		r.Cleanup.Credentials = "complete"
	}
	if pending, e := p.deleteOwnedTrust(ctx, r); e != nil {
		return vmSafe(e)
	} else if pending {
		return errors.New("CleanupPending")
	}
	if r.Attempt.Scratch != nil {
		id := r.Attempt.Scratch
		obj, e := p.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if e != nil && !apierrors.IsNotFound(e) {
			return vmSafe(e)
		}
		if e == nil {
			if identity(obj) != *id || !p.scratchMatches(obj, p.scratch(r)) {
				return state.ErrRecovery
			}
			uid, rv := obj.UID, obj.ResourceVersion
			if e = p.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); e != nil {
				return vmSafe(e)
			}
			return errors.New("CleanupPending")
		}
	}
	r.Cleanup.Scratch = "complete"
	_, e = p.Store.Save(ctx, cm, r)
	return vmSafe(e)
}
