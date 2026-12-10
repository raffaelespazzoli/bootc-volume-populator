package framework

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
)

const requestUIDLabel = "bootc-volume-populator.redhat-cop.com/request-uid"

// SecretSnapshot keeps a protected Secret's identity and payload in memory only.
type SecretSnapshot struct {
	UID       types.UID
	Type      corev1.SecretType
	Immutable bool
	Data      map[string][]byte
}

// ProtectSecrets snapshots every Secret a test must leave unchanged: all of
// them except request-owned copies and this release's Helm bookkeeping.
func ProtectSecrets(secrets []corev1.Secret, release string) map[types.NamespacedName]SecretSnapshot {
	out := map[types.NamespacedName]SecretSnapshot{}
	for _, s := range secrets {
		if _, owned := s.Labels[requestUIDLabel]; owned || helmStorage(s, release) {
			continue
		}
		data := make(map[string][]byte, len(s.Data))
		for k, v := range s.Data {
			data[k] = bytes.Clone(v)
		}
		out[types.NamespacedName{Namespace: s.Namespace, Name: s.Name}] = SecretSnapshot{UID: s.UID, Type: s.Type, Immutable: s.Immutable != nil && *s.Immutable, Data: data}
	}
	return out
}

func helmStorage(s corev1.Secret, release string) bool {
	version := s.Labels["version"]
	n, err := strconv.Atoi(version)
	return s.Type == "helm.sh/release.v1" && s.Labels["owner"] == "helm" && s.Labels["name"] == release &&
		err == nil && n > 0 && s.Name == "sh.helm.release.v1."+release+".v"+version
}

// SecretChanges reports protected Secrets that went missing or changed. It
// names only identities and fixed categories, never data or data keys.
func SecretChanges(expected map[types.NamespacedName]SecretSnapshot, current []corev1.Secret) []string {
	byName := map[types.NamespacedName]corev1.Secret{}
	for _, s := range current {
		byName[types.NamespacedName{Namespace: s.Namespace, Name: s.Name}] = s
	}
	var out []string
	for id, want := range expected {
		got, ok := byName[id]
		category := ""
		switch {
		case !ok:
			category = "missing"
		case got.UID != want.UID:
			category = "uid-changed"
		case got.Type != want.Type:
			category = "type-changed"
		case (got.Immutable != nil && *got.Immutable) != want.Immutable:
			category = "immutable-changed"
		case !sameData(got.Data, want.Data):
			category = "payload-changed"
		}
		if category != "" {
			out = append(out, id.String()+": "+category)
		}
	}
	sort.Strings(out)
	return out
}

func sameData(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		w, ok := b[k]
		if !ok || !bytes.Equal(v, w) {
			return false
		}
	}
	return true
}

// ErrIdentityChanged stops a conditional delete when a same-name replacement appeared.
var ErrIdentityChanged = errors.New("conditional deletion stopped: identity changed")

// DeleteOutcome classifies one UID/resourceVersion-preconditioned DELETE.
// Retry only a resourceVersion conflict, a re-read after NotFound, or this
// test's own admission fault while it is being withdrawn.
func DeleteOutcome(err error, faultMessage string) (done, retry bool, category string, _ error) {
	switch {
	case err == nil:
		return true, false, "deleted", nil
	case apierrors.IsConflict(err):
		return false, true, "conflict", nil
	case apierrors.IsNotFound(err):
		return false, true, "not-found", nil
	case faultMessage != "" && (apierrors.IsForbidden(err) || apierrors.IsInvalid(err)) && strings.Contains(err.Error(), faultMessage):
		return false, true, "isolated-admission-denial", nil
	default:
		return false, false, "unexpected-error", fmt.Errorf("conditional deletion failed: %w", err)
	}
}
