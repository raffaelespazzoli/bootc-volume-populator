package framework

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

func TestRetryWaitBounds(t *testing.T) {
	c, err := LoadConfig(env(map[string]string{"HOME": "/h", "BOOTC_RETRY_WAIT_SECONDS": "3600"}))
	if err != nil || c.RetryWait != time.Hour {
		t.Fatalf("retry wait 3600: %v %v", c.RetryWait, err)
	}
	if _, err := LoadConfig(env(map[string]string{"HOME": "/h", "BOOTC_RETRY_WAIT_SECONDS": "3601"})); err == nil {
		t.Fatal("retry wait above one hour accepted")
	}
}

func TestSetValueAndClone(t *testing.T) {
	base := map[string]any{"source": map[string]any{"allowedImage": "a"}, "retryLimit": 0.0}
	v, err := CloneValues(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetValue(v, "source.allowedImage", "b"); err != nil {
		t.Fatal(err)
	}
	if err := SetValue(v, "worker.image", "w"); err != nil {
		t.Fatal(err)
	}
	if base["source"].(map[string]any)["allowedImage"] != "a" {
		t.Fatal("clone shares nested maps")
	}
	want := map[string]any{"source": map[string]any{"allowedImage": "b"}, "retryLimit": 0.0, "worker": map[string]any{"image": "w"}}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("got %v", v)
	}
	if err := SetValue(v, "retryLimit.x", 1); err == nil {
		t.Fatal("descending into a scalar accepted")
	}
}

func TestRegistryHost(t *testing.T) {
	for image, want := range map[string]string{
		"kind-registry.ns.svc:5000/fixture:v1": "kind-registry.ns.svc",
		"quay.io/org/img@sha256:abc":           "quay.io",
	} {
		if got := RegistryHost(image); got != want {
			t.Errorf("%s: %s", image, got)
		}
	}
}

func secret(ns, name, uid string, typ corev1.SecretType, labels map[string]string, data string) corev1.Secret {
	return corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, UID: types.UID(uid), Labels: labels}, Type: typ, Data: map[string][]byte{"k": []byte(data)}}
}

func TestProtectSecretsExcludesDisposableIdentities(t *testing.T) {
	helm := map[string]string{"owner": "helm", "name": "fixture", "version": "3"}
	got := ProtectSecrets([]corev1.Secret{
		secret("s", "user", "1", corev1.SecretTypeOpaque, nil, "x"),
		secret("s", "copy", "2", corev1.SecretTypeOpaque, map[string]string{requestUIDLabel: "r"}, "x"),
		secret("s", "sh.helm.release.v1.fixture.v3", "3", "helm.sh/release.v1", helm, "x"),
		secret("s", "sh.helm.release.v1.fixture.v4", "4", "helm.sh/release.v1", helm, "x"),
		secret("s", "sh.helm.release.v1.other.v1", "5", "helm.sh/release.v1", map[string]string{"owner": "helm", "name": "other", "version": "1"}, "x"),
	}, "fixture")
	var names []string
	for id := range got {
		names = append(names, id.Name)
	}
	if len(got) != 3 || got[types.NamespacedName{Namespace: "s", Name: "user"}].UID != "1" {
		t.Fatalf("protected %v", names)
	}
	if _, ok := got[types.NamespacedName{Namespace: "s", Name: "sh.helm.release.v1.fixture.v4"}]; !ok {
		t.Fatal("helm secret with mismatched version label must stay protected")
	}
}

func TestSecretChangesCategories(t *testing.T) {
	base := secret("s", "a", "1", corev1.SecretTypeOpaque, nil, "x")
	expected := ProtectSecrets([]corev1.Secret{base}, "fixture")
	immutable := base
	immutable.Immutable = new(bool)
	*immutable.Immutable = true
	for name, tc := range map[string]struct {
		current []corev1.Secret
		want    []string
	}{
		"unchanged": {[]corev1.Secret{base}, nil},
		"missing":   {nil, []string{"s/a: missing"}},
		"uid":       {[]corev1.Secret{secret("s", "a", "2", corev1.SecretTypeOpaque, nil, "x")}, []string{"s/a: uid-changed"}},
		"type":      {[]corev1.Secret{secret("s", "a", "1", corev1.SecretTypeDockerConfigJson, nil, "x")}, []string{"s/a: type-changed"}},
		"immutable": {[]corev1.Secret{immutable}, []string{"s/a: immutable-changed"}},
		"payload":   {[]corev1.Secret{secret("s", "a", "1", corev1.SecretTypeOpaque, nil, "y")}, []string{"s/a: payload-changed"}},
	} {
		if got := SecretChanges(expected, tc.current); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
	leaked := secret("s", "a", "1", corev1.SecretTypeOpaque, nil, "secret-canary")
	if got := strings.Join(SecretChanges(expected, []corev1.Secret{leaked}), "\n"); strings.Contains(got, "secret-canary") || got != "s/a: payload-changed" {
		t.Fatalf("change report leaks data: %q", got)
	}
}

func TestDeleteOutcome(t *testing.T) {
	gr := schema.GroupResource{Resource: "pods"}
	const fault = "isolated cleanup test delete failure"
	for name, tc := range map[string]struct {
		err             error
		done, retry, ok bool
		category        string
	}{
		"deleted":          {nil, true, false, true, "deleted"},
		"conflict":         {apierrors.NewConflict(gr, "p", errors.New("rv")), false, true, true, "conflict"},
		"not found":        {apierrors.NewNotFound(gr, "p"), false, true, true, "not-found"},
		"own fault":        {apierrors.NewForbidden(gr, "p", errors.New("ValidatingAdmissionPolicy denied request: "+fault)), false, true, true, "isolated-admission-denial"},
		"foreign denial":   {apierrors.NewForbidden(gr, "p", errors.New("rbac")), false, false, false, "unexpected-error"},
		"unexpected error": {errors.New("boom"), false, false, false, "unexpected-error"},
	} {
		done, retry, category, err := DeleteOutcome(tc.err, fault)
		if done != tc.done || retry != tc.retry || (err == nil) != tc.ok || category != tc.category {
			t.Errorf("%s: done=%v retry=%v category=%s err=%v", name, done, retry, category, err)
		}
	}
}
