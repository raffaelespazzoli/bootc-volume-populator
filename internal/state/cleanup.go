package state

import (
	"context"
	"reflect"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// CleanupDiagnostic records bounded recovery information without changing outcome.
type CleanupDiagnostic struct {
	Version    int       `json:"version"`
	Reason     string    `json:"reason"`
	Resource   *Identity `json:"resource,omitempty"`
	ObservedAt string    `json:"observedAt"`
}

func (r Record) validateCleanupDiagnostic() error {
	d := r.CleanupDiagnostic
	if d == nil {
		return nil
	}
	if d.Version != 1 || !validTime(d.ObservedAt) || !oneOf(d.Reason, "CleanupPending", "WriterCessationRequired", "ResourceIdentityMismatch", "LibraryPrimeRetained", "LibraryVolumeRetained", "LibraryFinalizerRetained") {
		return ErrRecovery
	}
	if d.Resource != nil && (d.Resource.Name == "" || d.Resource.UID == "" || len(d.Resource.Name) > 253 || len(d.Resource.Namespace) > 63 || len(d.Resource.UID) > 128) {
		return ErrRecovery
	}
	return nil
}

// ProviderClean reports confirmed completion of provider-owned obligations only.
func (r Record) ProviderClean() bool {
	for _, status := range []string{r.Cleanup.Worker, r.Cleanup.Credentials, r.Cleanup.Scratch} {
		if status != "complete" && status != "not-created" {
			return false
		}
	}
	return r.Retry == nil || r.Retry.Reset == nil || r.Retry.Reset.Removed
}

// LibraryObligation observes library storage without deleting or modifying it.
// A same-name replacement is ambiguous and is retained for operator inspection.
func (s Store) LibraryObligation(ctx context.Context, r Record) (string, *Identity, error) {
	prime, err := s.Client.CoreV1().PersistentVolumeClaims(r.Prime.Namespace).Get(ctx, r.Prime.Name, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return "", nil, err
	}
	if err == nil {
		id := Identity{prime.Namespace, prime.Name, string(prime.UID)}
		if id != r.Prime.Identity {
			return "ResourceIdentityMismatch", &id, nil
		}
		return "LibraryPrimeRetained", &id, nil
	}
	volumes, err := s.Client.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return "", nil, err
	}
	for _, pv := range volumes.Items {
		linked := r.Prime.PV != nil && pv.Name == r.Prime.PV.Name || r.Result != nil && pv.Name == r.Result.PV.Name
		if c := pv.Spec.ClaimRef; c != nil {
			linked = linked || c.Namespace == r.Prime.Namespace && c.Name == r.Prime.Name && string(c.UID) == r.Prime.UID || c.Namespace == r.Request.Namespace && c.Name == r.Request.Name && string(c.UID) == r.Request.UID
		}
		if linked {
			id := Identity{Name: pv.Name, UID: string(pv.UID)}
			if r.Prime.PV != nil && pv.Name == r.Prime.PV.Name && string(pv.UID) != r.Prime.PV.UID || r.Result != nil && pv.Name == r.Result.PV.Name && string(pv.UID) != r.Result.PV.UID {
				return "ResourceIdentityMismatch", &id, nil
			}
			return "LibraryVolumeRetained", &id, nil
		}
	}
	return "", nil, nil
}

// Retire conditionally deletes only the observed protected record after fresh
// absence checks. Terminating original claims still hold the retention gate.
func (s Store) Retire(ctx context.Context, observed *corev1.ConfigMap, r Record) error {
	current, latest, err := s.Load(ctx, r.Request)
	if err != nil {
		return err
	}
	if observed.UID == "" || observed.ResourceVersion == "" || current.UID != observed.UID || current.ResourceVersion != observed.ResourceVersion || !reflect.DeepEqual(latest, r) || !r.ProviderClean() || r.Cleanup.Prime != "complete" || r.Cleanup.Finalizer != "complete" || r.CleanupDiagnostic != nil {
		return ErrRecovery
	}
	original, err := s.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err == nil && string(original.UID) == r.Request.UID {
		return ErrRecovery
	}
	reason, _, err := s.LibraryObligation(ctx, r)
	if err != nil {
		return err
	}
	if reason != "" {
		return ErrRecovery
	}
	if err = s.ProviderResourcesAbsent(ctx, r); err != nil {
		return err
	}
	uid, rv := current.UID, current.ResourceVersion
	return s.Client.CoreV1().ConfigMaps(s.Namespace).Delete(ctx, current.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}})
}

// ProviderResourcesAbsent rechecks recorded and deterministic core resource names.
// Presence (including replacements) never authorizes deletion or retirement.
func (s Store) ProviderResourcesAbsent(ctx context.Context, r Record) error {
	if r.Attempt == nil {
		return nil
	}
	a := r.Attempt
	if a.Worker != nil && a.WritersStoppedAt == "" && (a.VM == nil || a.VM.WritersStoppedAt == "") && (a.Appliance == nil || a.Appliance.WritersStoppedAt == "") {
		return ErrRecovery
	}
	refs := map[string][]*Identity{"pods": {}, "secrets": {a.CredentialCopy}, "persistentvolumeclaims": {a.Scratch}, "configmaps": {}}
	if a.VM == nil {
		refs["pods"] = append(refs["pods"], a.Worker)
	} else {
		refs["pods"] = append(refs["pods"], a.VM.Verifier)
		for i := range a.VM.Launchers {
			refs["pods"] = append(refs["pods"], &a.VM.Launchers[i])
		}
		refs["secrets"] = append(refs["secrets"], a.VM.PayloadSecret)
	}
	if a.Appliance != nil {
		refs["pods"] = append(refs["pods"], a.Appliance.Verifier)
		refs["configmaps"] = append(refs["configmaps"], a.Appliance.ConfigMap)
	}
	if r.Retry != nil && r.Retry.Reset != nil {
		refs["pods"] = append(refs["pods"], r.Retry.Reset.Pod)
	}
	roles := map[string][]string{"pods": {"reset", "verifier"}, "secrets": {"credentials", "payload"}, "persistentvolumeclaims": {"scratch"}, "configmaps": {"configuration"}}
	if a.VM == nil {
		roles["pods"] = append(roles["pods"], "worker")
	}
	for kind, names := range roles {
		for _, role := range names {
			refs[kind] = append(refs[kind], &Identity{Namespace: s.Namespace, Name: Name(role, r.InstallationID, r.Request.Namespace, r.Request.UID, a.Sequence)})
		}
	}
	for kind, ids := range refs {
		for _, id := range ids {
			if id == nil {
				continue
			}
			var err error
			switch kind {
			case "pods":
				_, err = s.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
			case "secrets":
				_, err = s.Client.CoreV1().Secrets(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
			case "persistentvolumeclaims":
				_, err = s.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
			case "configmaps":
				_, err = s.Client.CoreV1().ConfigMaps(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
			}
			if err == nil {
				return ErrRecovery
			}
			if !apierrors.IsNotFound(err) {
				return err
			}
		}
	}
	return nil
}
