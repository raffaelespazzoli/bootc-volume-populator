// Package credentials parses install-default registry dockerconfig Secrets.
package credentials

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	corev1 "k8s.io/api/core/v1"
)

// ErrUnavailable is a fixed safe diagnostic, never a parser or registry error.
var ErrUnavailable = errors.New("CredentialUnavailable")

// Auth is transient registry authorization. It must never be persisted or logged.
type Auth struct{ Username, Password string }

func authEntries(s *corev1.Secret) (map[string]json.RawMessage, error) {
	if s == nil {
		diag.Note("credential secret is nil")
		return nil, ErrUnavailable
	}
	key := ""
	switch s.Type {
	case corev1.SecretTypeDockerConfigJson:
		key = corev1.DockerConfigJsonKey
	case corev1.SecretTypeDockercfg:
		key = corev1.DockerConfigKey
	default:
		diag.Note("credential secret type unsupported", "namespace", s.Namespace, "name", s.Name, "type", string(s.Type))
		return nil, ErrUnavailable
	}
	b, ok := s.Data[key]
	if !ok || protocol.ValidateJSON(b, 1024*1024) != nil {
		diag.Note("credential secret dockerconfig key missing or invalid JSON", "namespace", s.Namespace, "name", s.Name, "key", key)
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
			diag.Note("credential secret rejects credsStore/helpers or failed unmarshal", "namespace", s.Namespace, "name", s.Name, "credsStore", config.CredsStore != "", "credHelpers", len(config.CredHelpers))
			return nil, ErrUnavailable
		}
		entries = config.Auths
	} else if json.Unmarshal(b, &entries) != nil {
		diag.Note("credential dockercfg unmarshal failed", "namespace", s.Namespace, "name", s.Name)
		return nil, ErrUnavailable
	}
	if entries == nil {
		entries = map[string]json.RawMessage{}
	}
	return entries, nil
}

func authFromEntry(raw json.RawMessage) (*Auth, error) {
	var entry struct {
		Username      string `json:"username"`
		Password      string `json:"password"`
		Auth          string `json:"auth"`
		IdentityToken string `json:"identitytoken"`
		RegistryToken string `json:"registrytoken"`
	}
	if json.Unmarshal(raw, &entry) != nil || entry.IdentityToken != "" || entry.RegistryToken != "" {
		diag.Note("credential auth entry rejected: tokens or unmarshal failure")
		return nil, ErrUnavailable
	}
	a := &Auth{Username: entry.Username, Password: entry.Password}
	if entry.Auth != "" {
		decoded, e := base64.StdEncoding.DecodeString(entry.Auth)
		if e != nil {
			_ = diag.Error(e, "credential auth field base64 decode failed")
			return nil, ErrUnavailable
		}
		u, p, ok := strings.Cut(string(decoded), ":")
		if !ok || (a.Username != "" && a.Username != u) || (a.Password != "" && a.Password != p) {
			diag.Note("credential auth field inconsistent with username/password")
			return nil, ErrUnavailable
		}
		a.Username = u
		a.Password = p
	}
	if a.Username == "" || a.Password == "" || strings.ContainsAny(a.Username, ":\r\n") || strings.ContainsAny(a.Password, "\r\n") {
		diag.Note("credential username/password shape invalid")
		return nil, ErrUnavailable
	}
	return a, nil
}

// Parse accepts the two Kubernetes formats and selects only the exact registry authority.
// Credential helpers, URL/path aliases and absent entries never invoke ambient fallback.
func Parse(s *corev1.Secret, registry string) (*Auth, error) {
	entries, err := authEntries(s)
	if err != nil {
		return nil, err
	}
	raw, ok := entries[registry]
	if !ok {
		diag.Note("credential secret has no entry for registry", "namespace", s.Namespace, "name", s.Name, "registry", registry)
		return nil, ErrUnavailable
	}
	return authFromEntry(raw)
}
