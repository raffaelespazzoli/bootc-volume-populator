package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// serveRegistry is an isolated integration-test fixture, never a conversion service.
// It reloads the mounted expected credential and returns only a deterministic manifest.
func serveRegistry(address, directory string) int {
	body := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json"}`)
	server := &http.Server{Addr: address, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(200)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/v2/fixture/manifests/") {
			w.WriteHeader(404)
			return
		}
		expected, e := os.ReadFile(filepath.Join(directory, "password"))
		if e != nil {
			w.WriteHeader(503)
			return
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "fixture" || subtle.ConstantTimeCompare([]byte(password), expected) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
		w.Header().Set("Docker-Content-Digest", fmt.Sprintf("sha256:%x", sha256.Sum256(body)))
		_, _ = w.Write(body)
	})}
	if server.ListenAndServe() != nil {
		return 1
	}
	return 0
}
