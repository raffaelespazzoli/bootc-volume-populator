// Package source validates and resolves the explicitly allowed fixture source.
package source

import (
	"context"
	_ "crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/distribution/reference"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
)

// ErrInvalidSource is safe to expose through library events.
var ErrInvalidSource = errors.New("InvalidSource")

// Validate rejects implicit registry/tag defaults.
func Validate(spec api.BootcImageSpec) (reference.Named, error) {
	image := spec.Image
	if strings.ContainsAny(image, " \t\r\n?#") || strings.Contains(image, "://") {
		diag.Note("source image rejected: unsafe characters or URL scheme", "image", image)
		return nil, ErrInvalidSource
	}
	slash := strings.IndexByte(image, '/')
	if slash < 1 {
		diag.Note("source image rejected: missing registry", "image", image)
		return nil, ErrInvalidSource
	}
	registry := image[:slash]
	if registry != "localhost" && !strings.ContainsAny(registry, ".:") {
		diag.Note("source image rejected: registry must contain a dot or be localhost", "image", image)
		return nil, ErrInvalidSource
	}
	named, err := reference.ParseNamed(image)
	if err != nil {
		_ = diag.Error(err, "source image parse failed", "image", image)
		return nil, ErrInvalidSource
	}
	_, tagged := named.(reference.Tagged)
	_, digested := named.(reference.Digested)
	if !tagged && !digested {
		diag.Note("source image rejected: tag or digest required", "image", image)
		return nil, ErrInvalidSource
	}
	return named, nil
}

// Resolver permits only the administrator's fixed fixture registry/repository.
// Its transport does not follow redirects, use ambient credentials or forward authorization.
// TrustPEM, when set, is the exclusive HTTPS root set. When empty, system roots are used.
// TLS verification is never disabled except insecure fixture HTTP mode.
type Resolver struct {
	ArbitrarySource bool
	AllowedImage    string
	Insecure        bool
	TrustPEM        []byte
}

// Resolve verifies a registry manifest and freezes its sha256 content digest.
func (r Resolver) Resolve(ctx context.Context, spec api.BootcImageSpec) (string, error) {
	return r.ResolveWithAuth(ctx, spec, nil)
}

// ResolveWithAuth uses only the selected credential, with redirects disabled.
func (r Resolver) ResolveWithAuth(ctx context.Context, spec api.BootcImageSpec, auth *credentials.Auth) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	named, err := Validate(spec)
	if err != nil {
		return "", err
	}
	if !r.ArbitrarySource {
		allowed, err := Validate(api.BootcImageSpec{Image: r.AllowedImage})
		if err != nil {
			_ = diag.Error(err, "allowed source image configuration invalid")
			return "", errors.New("UnsupportedConfiguration")
		}
		if named.String() != allowed.String() {
			diag.Note("source image not in allowed set", "image", named.String(), "allowed", allowed.String())
			return "", errors.New("UnsupportedConfiguration")
		}
	}
	if r.ArbitrarySource && r.Insecure {
		diag.Note("arbitrary HTTPS source cannot use insecure HTTP mode")
		return "", errors.New("UnsupportedConfiguration")
	}
	identifier := ""
	if d, ok := named.(reference.Digested); ok {
		identifier = d.Digest().String()
		if !strings.HasPrefix(identifier, "sha256:") {
			diag.Note("source digest algorithm unsupported", "digest", identifier)
			return "", errors.New("UnsupportedConfiguration")
		}
	} else {
		identifier = named.(reference.Tagged).Tag()
	}
	scheme := "https"
	if r.Insecure {
		scheme = "http"
	}
	host := reference.Domain(named)
	repository := reference.Path(named)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s://%s/v2/%s/manifests/%s", scheme, host, repository, identifier), nil)
	if err != nil {
		_ = diag.Error(err, "registry manifest request build failed", "host", host, "repository", repository)
		return "", ErrInvalidSource
	}
	if auth != nil {
		req.SetBasicAuth(auth.Username, auth.Password)
	}
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json")
	client, err := TrustedClient(r.Insecure, r.TrustPEM)
	if err != nil {
		return "", diag.Error(err, "registry TLS client setup failed", "host", host)
	}
	resp, err := client.Do(req)
	if err != nil {
		_ = diag.Error(err, "registry manifest request failed", "host", host, "repository", repository)
		return "", errors.New("RegistryUnavailable")
	}
	if resp.StatusCode == http.StatusUnauthorized && strings.HasPrefix(strings.ToLower(resp.Header.Get("WWW-Authenticate")), "bearer ") {
		challenge := resp.Header.Get("WWW-Authenticate")
		_ = resp.Body.Close()
		resp, err = bearerRequest(client, req, challenge, repository, auth)
		if err != nil {
			return "", diag.Error(err, "registry bearer authentication failed", "host", host, "repository", repository)
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		diag.Note("registry rejected credentials or anonymous pull", "host", host, "repository", repository, "status", resp.StatusCode)
		return "", errors.New("CredentialRejected")
	}
	// Missing tag/digest/repository is user-correctable; do not classify as transient
	// registry outage or bury the cause under RetryExhausted.
	if resp.StatusCode == http.StatusNotFound {
		diag.Note("registry manifest not found", "host", host, "repository", repository, "status", resp.StatusCode)
		return "", ErrInvalidSource
	}
	if resp.StatusCode != 200 {
		diag.Note("registry manifest unexpected status", "host", host, "repository", repository, "status", resp.StatusCode)
		return "", errors.New("RegistryUnavailable")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024+1))
	if err != nil || len(data) > 1024*1024 {
		_ = diag.Error(err, "registry manifest body unusable", "host", host, "repository", repository, "bytes", len(data))
		return "", errors.New("UnsupportedConfiguration")
	}
	var manifest struct {
		SchemaVersion int    `json:"schemaVersion"`
		MediaType     string `json:"mediaType"`
	}
	if json.Unmarshal(data, &manifest) != nil || manifest.SchemaVersion != 2 {
		diag.Note("registry manifest schema unsupported", "host", host, "repository", repository, "schemaVersion", manifest.SchemaVersion, "mediaType", manifest.MediaType)
		return "", errors.New("UnsupportedConfiguration")
	}
	return digestReference(named, identifier, data)
}
