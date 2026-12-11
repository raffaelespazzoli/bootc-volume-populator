package e2e

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFixtureImageRef(t *testing.T) {
	repo, reference, err := fixtureImageRef("localhost:5001/cleanup-fixture:abc123")
	if err != nil {
		t.Fatal(err)
	}
	if repo != "cleanup-fixture" || reference != "abc123" {
		t.Fatalf("ref = %s:%s", repo, reference)
	}
	if _, _, err := fixtureImageRef("example.test/cleanup-fixture:abc"); err == nil {
		t.Fatal("accepted a non-fixture tag")
	}
}

func TestRegistryManifestDigestFromHead(t *testing.T) {
	const want = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	var gets int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/cleanup-fixture/manifests/abc123" {
			http.NotFound(w, r)
			return
		}
		if !strings.Contains(r.Header.Get("Accept"), "application/vnd.oci.image.manifest.v1+json") {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if r.Method == http.MethodGet {
			gets++
		}
		w.Header().Set("Docker-Content-Digest", want)
	}))
	t.Cleanup(srv.Close)

	got, err := registryManifestDigest(t.Context(), srv.URL, "cleanup-fixture", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	if got != want || gets != 0 {
		t.Fatalf("digest=%s gets=%d", got, gets)
	}
}

func TestRegistryManifestDigestFallsBackToGet(t *testing.T) {
	const want = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Docker-Content-Digest", want)
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(srv.Close)

	got, err := registryManifestDigest(t.Context(), srv.URL, "cleanup-fixture", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("digest=%s", got)
	}
}

func TestRegistryManifestDigestRejectsMalformedAndMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Docker-Content-Digest", "sha256:short")
	}))
	t.Cleanup(srv.Close)
	if _, err := registryManifestDigest(t.Context(), srv.URL, "cleanup-fixture", "abc123"); err == nil {
		t.Fatal("accepted a malformed digest")
	}
	if _, err := registryManifestDigest(t.Context(), srv.URL, "../secret", "abc"); err == nil {
		t.Fatal("accepted an invalid repository")
	}
}
