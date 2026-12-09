package credentials

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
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
