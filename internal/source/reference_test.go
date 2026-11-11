package source

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"

	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
)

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
	if _, err := Validate(api.BootcImageSpec{Image: "registry.example.test/image:v1", PullSecretRef: &api.SecretReference{}}); err == nil {
		t.Fatal("empty secret name accepted")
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
	result, err := resolver.Resolve(context.Background(), api.BootcImageSpec{Image: image})
	expected := strings.TrimPrefix(server.URL, "http://") + "/fixture@" + fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body)))
	if err != nil || result != expected {
		t.Fatalf("resolve: %s %v", result, err)
	}
	_, err = resolver.Resolve(context.Background(), api.BootcImageSpec{Image: image, PullSecretRef: &api.SecretReference{Name: "private"}})
	if err == nil || calls != 1 {
		t.Fatal("private selection contacted anonymous registry")
	}
	_, err = resolver.Resolve(context.Background(), api.BootcImageSpec{Image: "attacker.test/fixture:v1"})
	if err == nil || calls != 1 {
		t.Fatal("unapproved registry contacted")
	}
}

func TestDigestQualifiedManifestMismatch(t *testing.T) {
	body := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json"}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer server.Close()
	prefix := strings.TrimPrefix(server.URL, "http://") + "/fixture@sha256:"
	exact := prefix + fmt.Sprintf("%x", sha256.Sum256(body))
	got, err := (Resolver{AllowedImage: exact, Insecure: true}).Resolve(context.Background(), api.BootcImageSpec{Image: exact})
	if err != nil || got != exact {
		t.Fatalf("exact digest: %s %v", got, err)
	}
	mismatch := prefix + strings.Repeat("0", 64)
	if _, err := (Resolver{AllowedImage: mismatch, Insecure: true}).Resolve(context.Background(), api.BootcImageSpec{Image: mismatch}); err != ErrInvalidSource {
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
	if _, e := resolver.Resolve(context.Background(), api.BootcImageSpec{Image: image}); e == nil || e.Error() != "CredentialRejected" {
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
	old := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = old }()
	previous := ""
	for _, name := range []string{"custom-one", "custom-two"} {
		image := strings.TrimPrefix(server.URL, "https://") + "/" + name + ":v1"
		got, err := (Resolver{ArbitrarySource: true, AllowedImage: "ignored.invalid/old:v1"}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, &credentials.Auth{Username: "selected", Password: "secret"})
		if err != nil || got == previous || !strings.Contains(got, "/"+name+"@sha256:") {
			t.Fatalf("dynamic source: %s %v", got, err)
		}
		previous = got
	}
}
