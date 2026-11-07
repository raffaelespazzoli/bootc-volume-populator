package provider

import (
	"context"
	"errors"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Observe continues final reporting and provider cleanup independently of library callbacks.
func (p *Provider) Observe(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.observeOnce(ctx)
		}
	}
}
func (p *Provider) observeOnce(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	records, err := p.Client.CoreV1().ConfigMaps(p.Store.Namespace).List(ctx, metav1.ListOptions{LabelSelector: state.Prefix + "installation-id=" + p.Store.InstallationID + "," + state.Prefix + "component=request-state"})
	if err != nil {
		return
	}
	for _, candidate := range records.Items {
		decoded, err := state.Decode([]byte(candidate.Data["request.json"]))
		if err != nil || candidate.Name != state.Name("request", p.Store.InstallationID, decoded.Request.Namespace, decoded.Request.UID, 0) {
			p.diagnoseRecord(ctx, &candidate)
			continue
		}
		cm, r, err := p.Store.Load(ctx, decoded.Request)
		if err != nil {
			// API/authentication failures do not establish corrupt durable state.
			// In particular, an old Pod's identity can be revoked during reinstall.
			if errors.Is(err, state.ErrRecovery) {
				p.diagnoseRecord(ctx, &candidate)
			}
			continue
		}
		claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
		missing := apierrors.IsNotFound(err) || err == nil && string(claim.UID) != r.Request.UID
		if err != nil && !apierrors.IsNotFound(err) {
			continue
		}
		if missing || claim.DeletionTimestamp != nil {
			// Provider resources may be reclaimed; cleanup never deletes prime/PV/result.
			_ = p.cleanup(ctx, cm, r)
			continue
		}
		if r.Result != nil {
			pv, e := p.Client.CoreV1().PersistentVolumes().Get(ctx, r.Result.PV.Name, metav1.GetOptions{})
			if e == nil && string(pv.UID) == r.Result.PV.UID && claim.Status.Phase == corev1.ClaimBound && claim.Spec.VolumeName == pv.Name && pv.Spec.ClaimRef != nil && string(pv.Spec.ClaimRef.UID) == r.Request.UID && pv.Spec.ClaimRef.Namespace == r.Request.Namespace && pv.Spec.ClaimRef.Name == r.Request.Name {
				r.Phase = "succeeded"
				r.Stage = "complete"
				r.Reason = "Succeeded"
				r.Cycle.Terminal = true
			}
			_, e = p.Client.CoreV1().PersistentVolumeClaims(r.Prime.Namespace).Get(ctx, r.Prime.Name, metav1.GetOptions{})
			if apierrors.IsNotFound(e) {
				r.Cleanup.Prime = "complete"
			}
			found := false
			for _, f := range claim.Finalizers {
				if f == "bootc-volume-populator.redhat-cop.com/populate-target-protection" {
					found = true
				}
			}
			if !found {
				r.Cleanup.Finalizer = "complete"
			}
			if _, e = p.Store.Save(ctx, cm, r); e != nil {
				continue
			}
			cm, r, e = p.Store.Load(ctx, r.Request)
			if e != nil {
				continue
			}
		}
		_ = p.project(ctx, r)
		if r.Phase == "failed" || r.Phase == "succeeded" {
			_ = p.cleanup(ctx, cm, r)
		}
	}
}
