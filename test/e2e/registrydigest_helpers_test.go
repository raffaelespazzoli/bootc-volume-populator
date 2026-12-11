package e2e

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const acceptManifests = "application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json"

var (
	registryClient = &http.Client{Timeout: 30 * time.Second}
	digestPattern  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	repoPattern    = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)
	refPattern     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
)

// fixtureImageRef splits a localhost:5001/<repo>:<tag> reference.
func fixtureImageRef(tag string) (string, string, error) {
	rest, ok := strings.CutPrefix(tag, "localhost:5001/")
	if !ok {
		return "", "", fmt.Errorf("unsupported fixture tag %q", tag)
	}
	repo, reference, ok := strings.Cut(rest, ":")
	if !ok || !repoPattern.MatchString(repo) || !refPattern.MatchString(reference) {
		return "", "", fmt.Errorf("unsupported fixture tag %q", tag)
	}
	return repo, reference, nil
}

// registryManifestDigest returns the Docker-Content-Digest for a tag on the fixture registry.
// HEAD is preferred; GET is used when the registry omits the digest header.
func registryManifestDigest(ctx context.Context, baseURL, repository, reference string) (string, error) {
	if !repoPattern.MatchString(repository) || !refPattern.MatchString(reference) {
		return "", fmt.Errorf("invalid fixture image reference %s:%s", repository, reference)
	}
	endpoint, err := url.JoinPath(baseURL, "v2", repository, "manifests", reference)
	if err != nil {
		return "", fmt.Errorf("registry manifest url: %w", err)
	}
	digest, status, err := manifestDigest(ctx, http.MethodHead, endpoint)
	if err != nil {
		return "", err
	}
	if status == http.StatusOK && digest != "" {
		return digest, nil
	}
	digest, status, err = manifestDigest(ctx, http.MethodGet, endpoint)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK || digest == "" {
		return "", fmt.Errorf("registry manifest %s:%s: status %d", repository, reference, status)
	}
	return digest, nil
}

func manifestDigest(ctx context.Context, method, endpoint string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return "", 0, fmt.Errorf("registry manifest request: %w", err)
	}
	req.Header.Set("Accept", acceptManifests)
	resp, err := registryClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("registry manifest request: %w", err)
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return "", resp.StatusCode, fmt.Errorf("registry manifest read: %w", err)
	}
	digest := strings.TrimSpace(resp.Header.Get("Docker-Content-Digest"))
	if digest != "" && !digestPattern.MatchString(digest) {
		return "", resp.StatusCode, fmt.Errorf("registry manifest digest malformed")
	}
	return digest, resp.StatusCode, nil
}
