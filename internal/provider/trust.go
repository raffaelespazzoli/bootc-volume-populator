package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// currentTrust reads the installation bundle for a new attempt. A configured
// path is read each time so a rotated mount is visible without a restart.
// Accepted attempts keep the immutable Secret already frozen for them.
func (p *Provider) currentTrust() ([]byte, error) {
	if p.TrustPath == "" {
		return append([]byte(nil), p.TrustPEM...), nil
	}
	bundle, err := os.ReadFile(p.TrustPath)
	if err != nil {
		_ = diag.Error(err, "installation trust bundle read failed", "path", p.TrustPath)
		return nil, state.ErrRecovery
	}
	if _, err = source.ParseTrustPEM(bundle); err != nil {
		return nil, diag.Error(err, "installation trust PEM parse failed", "path", p.TrustPath)
	}
	return bundle, nil
}

func trustSHA(r state.Record) string {
	if r.Attempt == nil {
		return ""
	}
	if r.Attempt.Invocation != nil {
		return r.Attempt.Invocation.TrustSHA256
	}
	return ""
}

// freezeTrust copies the installation bundle into an attempt-owned immutable Secret.
// A later rotation of the mounted bundle does not replace an accepted attempt.
func (p *Provider) freezeTrust(ctx context.Context, r *state.Record) error {
	sha := trustSHA(*r)
	if sha == "" {
		return nil
	}
	bundle, err := p.currentTrust()
	if err != nil {
		return err
	}
	if source.TrustFingerprint(bundle) != sha {
		return providerRecovery("frozen trust fingerprint mismatch")
	}
	name := state.Name("trust", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	immutable := true
	desired := &corev1.Secret{ObjectMeta: worker.Metadata(*r, p.Store.Namespace, name, "trust"), Immutable: &immutable, Data: map[string][]byte{"ca.crt": bundle}}
	secret, err := p.Client.CoreV1().Secrets(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		secret, err = p.Client.CoreV1().Secrets(p.Store.Namespace).Get(ctx, name, metav1.GetOptions{})
	}
	if err != nil || !p.trustMatches(secret, *r) || secret.DeletionTimestamp != nil {
		if err != nil {
			_ = diag.Error(err, "attempt trust secret create or read failed")
		} else {
			diag.Note("attempt trust secret identity or immutability mismatch")
		}
		return state.ErrRecovery
	}
	id := identity(secret)
	if r.Attempt.TrustBundle != nil && id != *r.Attempt.TrustBundle {
		return providerRecovery("attempt trust secret UID mismatch")
	}
	r.Attempt.TrustBundle = &id
	return nil
}

func (p *Provider) trustMatches(secret *corev1.Secret, r state.Record) bool {
	if secret == nil || secret.Immutable == nil || !*secret.Immutable || r.Attempt == nil || secret.Namespace != p.Store.Namespace || secret.Name != state.Name("trust", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence) {
		return false
	}
	sum := sha256.Sum256(secret.Data["ca.crt"])
	if _, err := source.ParseTrustPEM(secret.Data["ca.crt"]); err != nil || hex.EncodeToString(sum[:]) != trustSHA(r) {
		return false
	}
	meta := worker.Metadata(r, p.Store.Namespace, secret.Name, "trust")
	for k, v := range meta.Labels {
		if secret.Labels[k] != v {
			return false
		}
	}
	for k, v := range meta.Annotations {
		if secret.Annotations[k] != v {
			return false
		}
	}
	return true
}

// deleteOwnedTrust removes the attempt-owned trust Secret after the writer has
// stopped. A mismatched Secret is left in place. Absence is already clean.
func (p *Provider) deleteOwnedTrust(ctx context.Context, r state.Record) (bool, error) {
	if r.Attempt == nil || r.Attempt.TrustBundle == nil {
		return false, nil
	}
	id := r.Attempt.TrustBundle
	secret, err := p.Client.CoreV1().Secrets(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if identity(secret) != *id || !p.trustMatches(secret, r) {
		return false, providerRecovery("owned trust secret identity mismatch")
	}
	uid, rv := secret.UID, secret.ResourceVersion
	if err = p.Client.CoreV1().Secrets(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); err != nil && !apierrors.IsNotFound(err) {
		return false, err
	}
	return true, nil
}

// frozenTrust returns the reservation's bundle. A rotated installation file is ignored.
func (p *Provider) frozenTrust(ctx context.Context, r state.Record) ([]byte, error) {
	sha := trustSHA(r)
	if sha == "" {
		return nil, nil
	}
	if r.Attempt.TrustBundle == nil {
		return nil, providerRecovery("frozen trust reservation missing trust bundle identity")
	}
	secret, err := p.Client.CoreV1().Secrets(r.Attempt.TrustBundle.Namespace).Get(ctx, r.Attempt.TrustBundle.Name, metav1.GetOptions{})
	if err != nil || identity(secret) != *r.Attempt.TrustBundle || !p.trustMatches(secret, r) {
		if err != nil {
			_ = diag.Error(err, "frozen trust secret read failed")
		} else {
			diag.Note("frozen trust secret identity or content mismatch")
		}
		return nil, state.ErrRecovery
	}
	return append([]byte(nil), secret.Data["ca.crt"]...), nil
}
