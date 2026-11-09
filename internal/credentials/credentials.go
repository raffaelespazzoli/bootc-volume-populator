// Package credentials handles only explicitly selected registry credentials.
package credentials

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"regexp"
	"strings"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	corev1 "k8s.io/api/core/v1"
)

// ErrUnavailable is a fixed safe diagnostic, never a parser or registry error.
var ErrUnavailable = errors.New("CredentialUnavailable")
var ErrKey = errors.New("StateRecoveryRequired")
var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Key is controller-only installation configuration. Never serialize it.
type Key struct {
	ID    string
	Bytes []byte
}

func (k Key) Validate() error {
	if !uuid.MatchString(k.ID) || len(k.Bytes) < 32 {
		return ErrKey
	}
	return nil
}
func (k Key) Check() string {
	h := hmac.New(sha256.New, k.Bytes)
	h.Write([]byte("bootc-fingerprint-key-check-v1"))
	return hex.EncodeToString(h.Sum(nil))
}
func field(h hash.Hash, b []byte) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(b)))
	h.Write(n[:])
	h.Write(b)
}

// Token implements the exact length-prefixed v1 contract, including absent/empty distinctions.
func (k Key) Token(installation, namespace, uid string, s *corev1.Secret) (string, error) {
	if k.Validate() != nil || s == nil {
		return "", ErrKey
	}
	h := hmac.New(sha256.New, k.Bytes)
	for _, v := range []string{"bootc-credential-content-v1", installation, namespace, uid, string(s.Type)} {
		field(h, []byte(v))
	}
	for _, name := range []string{corev1.DockerConfigKey, corev1.DockerConfigJsonKey} {
		b, ok := s.Data[name]
		if ok {
			h.Write([]byte{1})
		} else {
			h.Write([]byte{0})
		}
		field(h, b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Auth is transient registry authorization. It must never be persisted or logged.
type Auth struct{ Username, Password string }

// Parse accepts the two Kubernetes formats and selects only the exact registry authority.
// Credential helpers, URL/path aliases and absent entries never invoke ambient fallback.
func Parse(s *corev1.Secret, registry string) (*Auth, error) {
	if s == nil {
		return nil, ErrUnavailable
	}
	key := ""
	switch s.Type {
	case corev1.SecretTypeDockerConfigJson:
		key = corev1.DockerConfigJsonKey
	case corev1.SecretTypeDockercfg:
		key = corev1.DockerConfigKey
	default:
		return nil, ErrUnavailable
	}
	b, ok := s.Data[key]
	if !ok || protocol.ValidateJSON(b, 1024*1024) != nil {
		return nil, ErrUnavailable
	}
	var entries map[string]json.RawMessage
	if s.Type == corev1.SecretTypeDockerConfigJson {
		var config struct {
			Auths       map[string]json.RawMessage `json:"auths"`
			CredsStore  string                     `json:"credsStore"`
			CredHelpers map[string]string          `json:"credHelpers"`
		}
		if json.Unmarshal(b, &config) != nil || config.CredsStore != "" || len(config.CredHelpers) > 0 {
			return nil, ErrUnavailable
		}
		entries = config.Auths
	} else if json.Unmarshal(b, &entries) != nil {
		return nil, ErrUnavailable
	}
	raw, ok := entries[registry]
	if !ok {
		return nil, ErrUnavailable
	}
	var entry struct {
		Username      string `json:"username"`
		Password      string `json:"password"`
		Auth          string `json:"auth"`
		IdentityToken string `json:"identitytoken"`
		RegistryToken string `json:"registrytoken"`
	}
	if json.Unmarshal(raw, &entry) != nil || entry.IdentityToken != "" || entry.RegistryToken != "" {
		return nil, ErrUnavailable
	}
	a := &Auth{Username: entry.Username, Password: entry.Password}
	if entry.Auth != "" {
		decoded, e := base64.StdEncoding.DecodeString(entry.Auth)
		if e != nil {
			return nil, ErrUnavailable
		}
		u, p, ok := strings.Cut(string(decoded), ":")
		if !ok || (a.Username != "" && a.Username != u) || (a.Password != "" && a.Password != p) {
			return nil, ErrUnavailable
		}
		a.Username = u
		a.Password = p
	}
	if a.Username == "" || a.Password == "" || strings.ContainsAny(a.Username, ":\r\n") || strings.ContainsAny(a.Password, "\r\n") {
		return nil, ErrUnavailable
	}
	return a, nil
}

// Data returns only supported keys; callers must validate before using a copy.
func Data(s *corev1.Secret) map[string][]byte {
	d := map[string][]byte{}
	for _, k := range []string{corev1.DockerConfigKey, corev1.DockerConfigJsonKey} {
		if b, ok := s.Data[k]; ok {
			d[k] = append([]byte(nil), b...)
		}
	}
	return d
}
