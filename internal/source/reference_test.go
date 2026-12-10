package source

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"

	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
)

func trustPEM(cert *x509.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
}

func TestCanonicalReferences(t *testing.T) {
	for _, image := range []string{"registry.example.test/team/image:v1", "localhost:5000/team/nested/image:v1", "registry.example.test/image@sha256:" + strings.Repeat("a", 64), "registry.example.test/image:v1@sha256:" + strings.Repeat("a", 64)} {
		if _, err := Validate(api.BootcImageSpec{Image: image}); err != nil {
			t.Errorf("rejected %s", image)
		}
	}
	for _, image := range []string{"image", "image:v1", "team/image:v1", "docker.io/image", "https://registry.example.test/image:v1", "registry.example.test/image:v1?x=y", "registry.example.test/image:v1#x", "user:password@registry.example.test/image:v1", "registry.example.test/image:latest\n"} {
		if _, err := Validate(api.BootcImageSpec{Image: image}); err == nil {
			t.Errorf("accepted %s", image)
		}
	}
}
func TestResolveActualManifestAndRejectCredentials(t *testing.T) {
	body := `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json"}`
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "" {
			t.Error("ambient authorization leaked")
		}
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	image := strings.TrimPrefix(server.URL, "http://") + "/fixture:v1"
	resolver := Resolver{AllowedImage: image, Insecure: true}
	result, err := resolver.ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, nil)
	expected := strings.TrimPrefix(server.URL, "http://") + "/fixture@" + fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body)))
	if err != nil || result != expected {
		t.Fatalf("resolve: %s %v", result, err)
	}
	_, err = resolver.ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: "attacker.test/fixture:v1"}, nil)
	if err == nil || calls != 1 {
		t.Fatal("unapproved registry contacted")
	}
}

func TestMissingManifestIsInvalidSource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"errors":[{"code":"MANIFEST_UNKNOWN","message":"manifest unknown"}]}`)
	}))
	defer server.Close()
	image := strings.TrimPrefix(server.URL, "http://") + "/fixture:missing"
	_, err := (Resolver{AllowedImage: image, Insecure: true}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, nil)
	if !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("missing manifest: %v", err)
	}
}

func TestDigestQualifiedManifestMismatch(t *testing.T) {
	body := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json"}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer server.Close()
	prefix := strings.TrimPrefix(server.URL, "http://") + "/fixture@sha256:"
	exact := prefix + fmt.Sprintf("%x", sha256.Sum256(body))
	got, err := (Resolver{AllowedImage: exact, Insecure: true}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: exact}, nil)
	if err != nil || got != exact {
		t.Fatalf("exact digest: %s %v", got, err)
	}
	mismatch := prefix + strings.Repeat("0", 64)
	if _, err := (Resolver{AllowedImage: mismatch, Insecure: true}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: mismatch}, nil); err != ErrInvalidSource {
		t.Fatalf("manifest mismatch accepted: %v", err)
	}
}

func TestSelectedAuthAndRedirectIsolation(t *testing.T) {
	leaked := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer target.Close()
	redirect := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "user" || p != "canary-password" {
			w.WriteHeader(401)
			return
		}
		if redirect {
			http.Redirect(w, r, target.URL, 302)
			return
		}
		fmt.Fprint(w, `{"schemaVersion":2}`)
	}))
	defer server.Close()
	image := strings.TrimPrefix(server.URL, "http://") + "/fixture:v1"
	resolver := Resolver{AllowedImage: image, Insecure: true}
	auth := &credentials.Auth{Username: "user", Password: "canary-password"}
	if _, e := resolver.ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, auth); e != nil {
		t.Fatal(e)
	}
	if _, e := resolver.ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, nil); e == nil || e.Error() != "CredentialRejected" {
		t.Fatal("anonymous fallback")
	}
	redirect = true
	if _, e := resolver.ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, auth); e == nil || strings.Contains(e.Error(), auth.Password) {
		t.Fatal("redirect accepted or leaked")
	}
	if leaked {
		t.Fatal("followed credential redirect")
	}
}

func TestArbitrarySourceResolvesDistinctAuthenticatedDigests(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "selected" || pass != "secret" {
			t.Error("selected auth missing")
		}
		fmt.Fprintf(w, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","path":%q}`, r.URL.Path)
	}))
	defer server.Close()
	previous := ""
	bundle := trustPEM(server.Certificate())
	for _, name := range []string{"custom-one", "custom-two"} {
		image := strings.TrimPrefix(server.URL, "https://") + "/" + name + ":v1"
		got, err := (Resolver{ArbitrarySource: true, AllowedImage: "ignored.invalid/old:v1", TrustPEM: bundle}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, &credentials.Auth{Username: "selected", Password: "secret"})
		if err != nil || got == previous || !strings.Contains(got, "/"+name+"@sha256:") {
			t.Fatalf("dynamic source: %s %v", got, err)
		}
		previous = got
	}
	// Empty TrustPEM uses system roots; a self-signed httptest peer must still fail closed.
	if _, err := (Resolver{ArbitrarySource: true}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: strings.TrimPrefix(server.URL, "https://") + "/custom-one:v1"}, &credentials.Auth{Username: "selected", Password: "secret"}); err == nil || err == ErrTrust {
		t.Fatalf("empty trust must use system roots and reject untrusted peer: %v", err)
	}
	if _, err := (Resolver{ArbitrarySource: true, TrustPEM: []byte("not a certificate")}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: strings.TrimPrefix(server.URL, "https://") + "/custom-one:v1"}, nil); err != ErrTrust {
		t.Fatalf("malformed trust fell open: %v", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "unrelated"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	image := strings.TrimPrefix(server.URL, "https://") + "/custom-one:v1"
	if _, err := (Resolver{ArbitrarySource: true, TrustPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, &credentials.Auth{Username: "selected", Password: "secret"}); err == nil || err.Error() != "RegistryUnavailable" {
		t.Fatalf("untrusted peer accepted: %v", err)
	}
}
