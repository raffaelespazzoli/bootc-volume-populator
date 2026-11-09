package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMountedDefaultRereadOnEveryConsumption(t *testing.T) {
	password := "old"
	body := `{"schemaVersion":2}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		if u != "user" || p != password {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	image := fmt.Sprintf("%s/fixture@sha256:%x", host, sha256.Sum256([]byte(body)))
	dir := t.TempDir()
	write := func() {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, ".dockerconfigjson"), []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"%s"}}}`, host, password)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	if got := verifySource(image, dir, "kubernetes.io/dockerconfigjson", true); got != "" {
		t.Fatal(got)
	}
	password = "rotated"
	write()
	if got := verifySource(image, dir, "kubernetes.io/dockerconfigjson", true); got != "" {
		t.Fatal("mounted rotation rejected", got)
	}
	if got := verifySource(image, "", "", true); got != "CredentialRejected" {
		t.Fatal("fell back", got)
	}
}

// Execute run in a subprocess so its exit status, output and filesystem effects
// are tested together, using valid writable output and scratch directories.
func TestRunRejectsCredentials(t *testing.T) {
	if os.Getenv("BOOTC_WORKER_TEST_CHILD") == "1" {
		flag.CommandLine = flag.NewFlagSet("worker", flag.ExitOnError)
		os.Args = append([]string{"worker"}, strings.Split(os.Getenv("BOOTC_WORKER_TEST_ARGS"), "\n")...)
		os.Exit(run())
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer server.Close()
	dir := t.TempDir()
	canary := "credential-canary-do-not-expose"
	os.WriteFile(filepath.Join(dir, ".dockerconfigjson"), []byte(fmt.Sprintf(`{"auths":{"%s":{"username":"user","password":"%s"}}}`, strings.TrimPrefix(server.URL, "http://"), canary)), 0600)
	output := filepath.Join(t.TempDir(), "disk.raw")
	result := filepath.Join(t.TempDir(), "result")
	args := []string{"--source", strings.TrimPrefix(server.URL, "http://") + "/fixture@sha256:" + strings.Repeat("a", 64), "--output", output, "--scratch", t.TempDir(), "--result", result, "--credentials-directory", dir, "--credential-type", "kubernetes.io/dockerconfigjson", "--insecure-registry"}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunRejectsCredentials$")
	cmd.Env = append(os.Environ(), "BOOTC_WORKER_TEST_CHILD=1", "BOOTC_WORKER_TEST_ARGS="+strings.Join(args, "\n"))
	captured, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("authentication bypass succeeded")
	}
	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	var outcome struct{ Outcome, Stage, Category string }
	if json.Unmarshal(data, &outcome) != nil || outcome.Outcome != "failed" || outcome.Stage != "pulling" || outcome.Category != "CredentialRejected" {
		t.Fatalf("wrong outcome: %s", data)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("rejected authentication wrote output")
	}
	if strings.Contains(string(captured)+string(data), canary) {
		t.Fatal("credential leaked")
	}
}
