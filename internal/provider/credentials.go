package provider

import (
	"context"
	"errors"
	"time"

	"github.com/distribution/reference"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var errCredentialRead = errors.New("credential read temporarily unavailable")

func (p *Provider) preflight(ctx context.Context, r *state.Record, input api.BootcImage) (*corev1.Secret, error) {
	return p.observeInput(ctx, r, input, true)
}

// observeInput re-reads the install-default Secret on every call. There is no
// tenant pullSecretRef and no content fingerprint/caching.
func (p *Provider) observeInput(ctx context.Context, r *state.Record, input api.BootcImage, resolve bool) (*corev1.Secret, error) {
	mode, namespace, name := "anonymous", "", ""
	var def *string
	if p.SourcePullSecretName != "" {
		v := p.SourcePullSecretName
		def = &v
		mode, namespace, name = "default", p.Store.Namespace, v
	}
	o := &state.InputObservation{
		Source:     state.SourceObservation{State: "present", Namespace: input.Namespace, Name: input.Name, UID: string(input.UID), Image: input.Spec.Image},
		Selection:  state.SelectionObservation{Mode: mode, DefaultSecretName: def},
		Credential: state.CredentialObservation{State: "anonymous"},
		ObservedAt: p.now().UTC().Format(time.RFC3339),
	}
	previous := r.InputObservation
	r.InputObservation = o
	named, err := source.Validate(input.Spec)
	if err != nil {
		o.Source.State = "invalid"
		if mode != "anonymous" {
			o.Credential = state.CredentialObservation{State: "inaccessible", Namespace: namespace, Name: name}
		}
		return nil, diag.Error(err, "bootc source validation failed", "namespace", input.Namespace, "name", input.Name)
	}
	cred := state.Credential{Mode: mode}
	var secret *corev1.Secret
	var auth *credentials.Auth
	if mode != "anonymous" {
		o.Credential = state.CredentialObservation{State: "inaccessible", Namespace: namespace, Name: name}
		secret, err = p.Client.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if !apierrors.IsNotFound(err) && !apierrors.IsForbidden(err) {
				r.InputObservation = previous
				_ = diag.Error(err, "install-default credential secret read failed", "namespace", namespace, "name", name)
				return nil, errCredentialRead
			}
			if apierrors.IsNotFound(err) {
				o.Credential.State = "missing"
				_ = diag.Error(err, "install-default credential secret missing", "namespace", namespace, "name", name)
			} else {
				_ = diag.Error(err, "install-default credential secret inaccessible", "namespace", namespace, "name", name)
			}
			return nil, credentials.ErrUnavailable
		}
		o.Credential = state.CredentialObservation{State: "invalid", Namespace: namespace, Name: name}
		auth, err = credentials.Parse(secret, reference.Domain(named))
		if err != nil {
			return nil, diag.Error(err, "install-default credential secret parse failed", "namespace", namespace, "name", name)
		}
		if secret.DeletionTimestamp != nil || secret.UID == "" || secret.ResourceVersion == "" {
			diag.Note("install-default credential secret unusable", "namespace", namespace, "name", name)
			return nil, credentials.ErrUnavailable
		}
		o.Credential.State = "present"
		cred = state.Credential{Mode: mode, Namespace: namespace, Name: name, Type: string(secret.Type)}
	}
	if !resolve {
		return secret, nil
	}
	resolver := p.Resolver
	if (r.SchemaVersion == 2 || r.SchemaVersion == 3) && p.GuestResolver != nil {
		resolver = *p.GuestResolver
	}
	if frozen, e := p.frozenTrust(ctx, *r); e != nil {
		return nil, e
	} else if frozen != nil {
		resolver.TrustPEM = frozen
	}
	digest, err := resolver.ResolveWithAuth(ctx, input.Spec, auth)
	if err != nil {
		return nil, diag.Error(err, "source digest resolution failed", "namespace", input.Namespace, "name", input.Name)
	}
	r.Input = &state.Input{Source: identity(&input), Image: input.Spec.Image, ResolvedDigest: digest, Credential: cred}
	return secret, nil
}
