package provider

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/distribution/reference"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var errCredentialRead = errors.New("credential read temporarily unavailable")

func (p *Provider) preflight(ctx context.Context, r *state.Record, input api.BootcImage) (*corev1.Secret, error) {
	return p.observeInput(ctx, r, input, true)
}

func (p *Provider) observeInput(ctx context.Context, r *state.Record, input api.BootcImage, resolve bool) (*corev1.Secret, error) {
	mode, namespace, name := "anonymous", "", ""
	var pull, def *string
	if p.SourcePullSecretName != "" {
		v := p.SourcePullSecretName
		def = &v
	}
	if input.Spec.PullSecretRef != nil {
		v := input.Spec.PullSecretRef.Name
		pull = &v
		mode, namespace, name = "explicit", input.Namespace, v
	} else if def != nil {
		mode, namespace, name = "default", p.Store.Namespace, *def
	}
	o := &state.InputObservation{Source: state.SourceObservation{State: "present", Namespace: input.Namespace, Name: input.Name, UID: string(input.UID), Image: input.Spec.Image, PullSecretName: pull}, Selection: state.SelectionObservation{Mode: mode, DefaultSecretName: def}, Credential: state.CredentialObservation{State: "anonymous"}, ObservedAt: p.now().UTC().Format(time.RFC3339)}
	// All deployed controllers require the key; legacy anonymous unit fixtures remain compatible.
	if mode != "anonymous" && p.CredentialKey.Validate() != nil {
		return nil, state.ErrRecovery
	}
	previous := r.InputObservation
	r.InputObservation = o
	named, err := source.Validate(input.Spec)
	if err != nil {
		o.Source.State = "invalid"
		if mode != "anonymous" {
			o.Credential = state.CredentialObservation{State: "inaccessible", Namespace: namespace, Name: name}
		}
		return nil, err
	}
	cred := state.Credential{Mode: mode}
	var secret *corev1.Secret
	var auth *credentials.Auth
	if mode != "anonymous" {
		o.Credential = state.CredentialObservation{State: "inaccessible", Namespace: namespace, Name: name}
		// The API server enforces administrator-managed resourceNames grants. Never list/watch user Secrets.
		secret, err = p.Client.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if !apierrors.IsNotFound(err) && !apierrors.IsForbidden(err) {
				r.InputObservation = previous
				return nil, errCredentialRead
			}
			if apierrors.IsNotFound(err) {
				o.Credential.State = "missing"
			}
			return nil, credentials.ErrUnavailable
		}
		token, e := p.CredentialKey.Token(r.InstallationID, r.Request.Namespace, r.Request.UID, secret)
		if e != nil {
			return nil, state.ErrRecovery
		}
		o.Credential = state.CredentialObservation{State: "invalid", Namespace: namespace, Name: name, UID: string(secret.UID), ResourceVersion: secret.ResourceVersion, FingerprintKeyID: p.CredentialKey.ID, FingerprintKeyCheck: p.CredentialKey.Check(), ChangeToken: token}
		auth, err = credentials.Parse(secret, reference.Domain(named))
		if err != nil {
			return nil, err
		}
		if secret.DeletionTimestamp != nil || secret.UID == "" || secret.ResourceVersion == "" {
			return nil, credentials.ErrUnavailable
		}
		o.Credential.State = "present"
		cred = state.Credential{Mode: mode, Namespace: namespace, Name: name, UID: string(secret.UID), ResourceVersion: secret.ResourceVersion, Type: string(secret.Type)}
	}
	if !resolve {
		return secret, nil
	}
	resolver := p.Resolver
	// Runtime policy follows the reservation; changing new-admission mode must not
	// route a retained guest attempt through fixture HTTP/allowlist configuration.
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
		return nil, err
	}
	r.Input = &state.Input{Source: identity(&input), Image: input.Spec.Image, ResolvedDigest: digest, Credential: cred}
	return secret, nil
}

func (p *Provider) copyName(r state.Record) string {
	return state.Name("credentials", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
}
func (p *Provider) copyMatches(s *corev1.Secret, r state.Record) bool {
	if s == nil || s.UID == "" || s.Namespace != p.Store.Namespace || s.Name != p.copyName(r) || len(s.OwnerReferences) != 0 || s.Immutable == nil || !*s.Immutable || r.Input == nil || r.Input.Credential.Mode != "explicit" || string(s.Type) != r.Input.Credential.Type {
		return false
	}
	meta := worker.Metadata(r, p.Store.Namespace, s.Name, "credentials")
	for k, v := range meta.Labels {
		if s.Labels[k] != v {
			return false
		}
	}
	for k, v := range meta.Annotations {
		if s.Annotations[k] != v {
			return false
		}
	}
	if !reflect.DeepEqual(s.Data, credentials.Data(s)) {
		return false
	}
	if r.InputObservation == nil || r.InputObservation.CheckKey(p.CredentialKey) != nil {
		return false
	}
	token, err := p.CredentialKey.Token(r.InstallationID, r.Request.Namespace, r.Request.UID, s)
	return err == nil && token == r.InputObservation.Credential.ChangeToken
}

// ensureCopy closes ambiguous creation gaps without changing accepted credential bytes.
func (p *Provider) ensureCopy(ctx context.Context, r *state.Record, selected *corev1.Secret) error {
	if r.Input.Credential.Mode != "explicit" {
		return nil
	}
	s, err := p.Client.CoreV1().Secrets(p.Store.Namespace).Get(ctx, p.copyName(*r), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		if r.Attempt.CredentialCopy != nil {
			return state.ErrRecovery
		}
		if selected == nil {
			selected, err = p.Client.CoreV1().Secrets(r.Input.Credential.Namespace).Get(ctx, r.Input.Credential.Name, metav1.GetOptions{})
			if err != nil {
				return state.ErrRecovery
			}
		}
		token, e := p.CredentialKey.Token(r.InstallationID, r.Request.Namespace, r.Request.UID, selected)
		if e != nil || string(selected.UID) != r.Input.Credential.UID || token != r.InputObservation.Credential.ChangeToken {
			return state.ErrRecovery
		}
		immutable := true
		desired := &corev1.Secret{ObjectMeta: worker.Metadata(*r, p.Store.Namespace, p.copyName(*r), "credentials"), Type: selected.Type, Data: credentials.Data(selected), Immutable: &immutable}
		s, err = p.Client.CoreV1().Secrets(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			s, err = p.Client.CoreV1().Secrets(p.Store.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
		}
	}
	if err != nil || !p.copyMatches(s, *r) || s.DeletionTimestamp != nil {
		return state.ErrRecovery
	}
	if r.Attempt.CredentialCopy != nil && identity(s) != *r.Attempt.CredentialCopy {
		return state.ErrRecovery
	}
	id := identity(s)
	r.Attempt.CredentialCopy = &id
	r.Cleanup.Credentials = "pending"
	return nil
}
