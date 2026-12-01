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
	"k8s.io/apimachinery/pkg/util/validation"
)

// ErrInvalidSource is safe to expose through library events.
var ErrInvalidSource = errors.New("InvalidSource")

// Validate rejects implicit registry/tag defaults and invalid Secret names.
func Validate(spec api.BootcImageSpec) (reference.Named, error) {
	image := spec.Image
	if strings.ContainsAny(image, " \t\r\n?#") || strings.Contains(image, "://") {
		return nil, ErrInvalidSource
	}
	slash := strings.IndexByte(image, '/')
	if slash < 1 {
		return nil, ErrInvalidSource
	}
	registry := image[:slash]
	if registry != "localhost" && !strings.ContainsAny(registry, ".:") {
		return nil, ErrInvalidSource
	}
	named, err := reference.ParseNamed(image)
	if err != nil {
		return nil, ErrInvalidSource
	}
	_, tagged := named.(reference.Tagged)
	_, digested := named.(reference.Digested)
	if !tagged && !digested {
		return nil, ErrInvalidSource
	}
	if spec.PullSecretRef != nil && len(validation.IsDNS1123Subdomain(spec.PullSecretRef.Name)) != 0 {
		return nil, errors.New("CredentialUnavailable")
	}
	return named, nil
}

// Resolver permits only the administrator's fixed fixture registry/repository.
// Its transport does not follow redirects, use ambient credentials or forward authorization.
// TrustPEM is the only HTTPS root set. An empty bundle fails closed; TLS is never disabled.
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
	if spec.PullSecretRef != nil && auth == nil {
		return "", errors.New("UnsupportedConfiguration")
	}
	if !r.ArbitrarySource {
		allowed, err := Validate(api.BootcImageSpec{Image: r.AllowedImage})
		if err != nil {
			return "", errors.New("UnsupportedConfiguration")
		}
		if named.String() != allowed.String() {
			return "", errors.New("UnsupportedConfiguration")
		}
	}
	if r.ArbitrarySource && r.Insecure {
		return "", errors.New("UnsupportedConfiguration")
	}
	identifier := ""
	if d, ok := named.(reference.Digested); ok {
		identifier = d.Digest().String()
		if !strings.HasPrefix(identifier, "sha256:") {
			return "", errors.New("UnsupportedConfiguration")
		}
	} else {
		identifier = named.(reference.Tagged).Tag()
	}
	scheme := "https"
	if r.Insecure {
		scheme = "http"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s://%s/v2/%s/manifests/%s", scheme, reference.Domain(named), reference.Path(named), identifier), nil)
	if err != nil {
		return "", ErrInvalidSource
	}
	if auth != nil {
		req.SetBasicAuth(auth.Username, auth.Password)
	}
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json")
	client, err := TrustedClient(r.Insecure, r.TrustPEM)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("RegistryUnavailable")
	}
	if resp.StatusCode == http.StatusUnauthorized && strings.HasPrefix(strings.ToLower(resp.Header.Get("WWW-Authenticate")), "bearer ") {
		challenge := resp.Header.Get("WWW-Authenticate")
		_ = resp.Body.Close()
		resp, err = bearerRequest(client, req, challenge, reference.Path(named), auth)
		if err != nil {
			return "", err
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return "", errors.New("CredentialRejected")
	}
	if resp.StatusCode != 200 {
		return "", errors.New("RegistryUnavailable")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024+1))
	if err != nil || len(data) > 1024*1024 {
		return "", errors.New("UnsupportedConfiguration")
	}
	var manifest struct {
		SchemaVersion int    `json:"schemaVersion"`
		MediaType     string `json:"mediaType"`
	}
	if json.Unmarshal(data, &manifest) != nil || manifest.SchemaVersion != 2 {
		return "", errors.New("UnsupportedConfiguration")
	}
	return digestReference(named, identifier, data)
}
