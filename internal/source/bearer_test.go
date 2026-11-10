package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
)

func TestBearerSameOriginPullAndNoFallback(t *testing.T) {
	for _, correct := range []bool{true, false} {
		t.Run(fmt.Sprint(correct), func(t *testing.T) {
			var server *httptest.Server
			tokenCalls := 0
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				host := strings.TrimPrefix(server.URL, "http://")
				if r.URL.Path == "/token" {
					tokenCalls++
					u, p, ok := r.BasicAuth()
					if !ok || u != "selected" || p != "password" {
						w.WriteHeader(401)
						return
					}
					if r.URL.Query().Get("scope") != "repository:private/source:pull" || r.URL.Query().Get("service") != host {
						t.Error("wrong token scope")
					}
					fmt.Fprint(w, `{"token":"bounded-token"}`)
					return
				}
				if r.Header.Get("Authorization") != "Bearer bounded-token" {
					w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="%s",scope="repository:private/source:pull"`, server.URL, host))
					w.WriteHeader(401)
					return
				}
				fmt.Fprint(w, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[]}`)
			}))
			defer server.Close()
			image := strings.TrimPrefix(server.URL, "http://") + "/private/source:v1"
			password := "bad"
			if correct {
				password = "password"
			}
			got, err := (Resolver{AllowedImage: image, Insecure: true}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, &credentials.Auth{Username: "selected", Password: password})
			if correct && (err != nil || !strings.Contains(got, "@sha256:")) {
				t.Fatalf("resolve: %s %v", got, err)
			}
			if !correct && (err == nil || err.Error() != "CredentialRejected") {
				t.Fatalf("invalid credential fallback: %s %v", got, err)
			}
			if tokenCalls != 1 {
				t.Fatalf("token calls %d", tokenCalls)
			}
		})
	}
}
func TestBearerNeverForwardsToOtherRealmOrRedirect(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked = true }))
	defer other.Close()
	for _, variant := range []string{"foreign-realm", "wrong-scope", "redirect"} {
		t.Run(variant, func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				host := strings.TrimPrefix(server.URL, "http://")
				realm := server.URL + "/token"
				scope := "repository:private/source:pull"
				if variant == "foreign-realm" {
					realm = other.URL + "/token"
				}
				if variant == "wrong-scope" {
					scope = "repository:other/source:pull,push"
				}
				if r.URL.Path == "/token" {
					http.Redirect(w, r, other.URL, 302)
					return
				}
				w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s",service="%s",scope="%s"`, realm, host, scope))
				w.WriteHeader(401)
			}))
			defer server.Close()
			image := strings.TrimPrefix(server.URL, "http://") + "/private/source:v1"
			_, err := (Resolver{AllowedImage: image, Insecure: true}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, &credentials.Auth{Username: "canary", Password: "secret"})
			if err == nil || leaked {
				t.Fatalf("unsafe token forwarding: %v leaked=%v", err, leaked)
			}
		})
	}
}
