package credentials

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestParseSelectedFormats(t *testing.T) {
	for _, format := range []corev1.SecretType{corev1.SecretTypeDockerConfigJson, corev1.SecretTypeDockercfg} {
		data := `{"registry.test":{"auth":"dXNlcjpwYXNz"}}`
		key := corev1.DockerConfigKey
		if format == corev1.SecretTypeDockerConfigJson {
			data = `{"auths":` + data + `}`
			key = corev1.DockerConfigJsonKey
		}
		s := &corev1.Secret{Type: format, Data: map[string][]byte{key: []byte(data)}}
		a, e := Parse(s, "registry.test")
		if e != nil || a.Username != "user" || a.Password != "pass" {
			t.Fatal("supported credential rejected")
		}
		if _, e = Parse(s, "other.test"); e != ErrUnavailable {
			t.Fatal("registry scope bypass")
		}
	}
	for _, data := range []string{`null`, `{}`, `{"auths":{"registry.test":{"auth":"bad-canary"}}}`, `{"auths":{"registry.test":{"username":"u","password":"p"}},"credsStore":"ambient"}`, `{"auths":{"registry.test":{"username":"u","password":"p"}},"auths":{}}`} {
		_, e := Parse(&corev1.Secret{Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(data)}}, "registry.test")
		if e != ErrUnavailable {
			t.Fatalf("invalid accepted: %v", e)
		}
	}
}
func TestContentTokenAndKey(t *testing.T) {
	k := Key{ID: "11111111-1111-1111-1111-111111111111", Bytes: []byte(strings.Repeat("k", 32))}
	s := &corev1.Secret{Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{}}`)}}
	token, e := k.Token("installation", "tenant", "claim", s)
	if e != nil {
		t.Fatal(e)
	}
	// Independent Python struct.pack/HMAC golden value, not this implementation's encoding.
	if token != "ddd1a9cc69dae1f8dfb1a2be5684ac59f48432288bb8675e584c38988bcea0e8" {
		t.Fatalf("token=%s", token)
	}
	metadata := s.DeepCopy()
	metadata.ObjectMeta = metav1.ObjectMeta{Labels: map[string]string{"changed": "yes"}, ResourceVersion: "999"}
	metadata.Data["irrelevant"] = []byte("other")
	same, _ := k.Token("installation", "tenant", "claim", metadata)
	if same != token {
		t.Fatal("metadata affected content token")
	}
	for _, mutate := range []func(*corev1.Secret){func(s *corev1.Secret) { s.Type = corev1.SecretTypeOpaque }, func(s *corev1.Secret) { s.Data[corev1.DockerConfigKey] = []byte{} }, func(s *corev1.Secret) { s.Data[corev1.DockerConfigJsonKey] = []byte(`{}`) }} {
		c := s.DeepCopy()
		mutate(c)
		different, _ := k.Token("installation", "tenant", "claim", c)
		if different == token {
			t.Fatal("content change missed")
		}
	}
	if _, e = (Key{}).Token("i", "n", "u", s); e != ErrKey {
		t.Fatal("invalid key accepted")
	}
	changed := Key{ID: k.ID, Bytes: []byte(strings.Repeat("z", 32))}
	if changed.Check() == k.Check() {
		t.Fatal("reused key ID hides replacement")
	}
}
