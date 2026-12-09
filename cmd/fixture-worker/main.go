// The fixture worker produces simulated bytes only; it never invokes a converter.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"

	"github.com/distribution/reference"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	imagesource "github.com/redhat-cop/bootc-volume-populator/internal/source"
	corev1 "k8s.io/api/core/v1"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/fixture"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

func main() { os.Exit(run()) }
func run() int {
	source := flag.String("source", "", "frozen digest-qualified source")
	output := flag.String("output", "/output/disk.raw", "persistent fixture output")
	scratch := flag.String("scratch", "/scratch", "separate scratch mount")
	result := flag.String("result", "/dev/termination-log", "termination result")
	verify := flag.Bool("verify-only", false, "read persisted simulated output")
	credentialDir := flag.String("credentials-directory", "", "selected read-only credential mount")
	insecure := flag.Bool("insecure-registry", false, "allow explicitly configured fixture HTTP registry")
	credentialType := flag.String("credential-type", "", "selected Kubernetes credential type")
	registryListen := flag.String("test-registry-listen", "", "isolated integration fixture registry address")
	flag.Parse()
	if *registryListen != "" {
		return serveRegistry(*registryListen, *credentialDir)
	}
	if *verify {
		if err := fixture.Verify(*output); err != nil {
			_ = diag.Error(err, "fixture verify-only failed", "output", *output)
			return 1
		}
		return 0
	}
	o := protocol.Outcome{SchemaVersion: 1, Outcome: "failed", Stage: "verifying", Category: "OutputVerificationFailed"}
	code := 1
	authenticated := verifySource(*source, *credentialDir, *credentialType, *insecure)
	if authenticated != "" {
		o.Stage = "pulling"
		o.Category = authenticated
	}
	if authenticated == "" && strings.Contains(*source, "@sha256:") && filepath.Clean(*scratch) != filepath.Dir(filepath.Clean(*output)) {
		// Exercise the scratch mount separately without leaking source or credential data.
		if err := os.WriteFile(filepath.Join(*scratch, "simulated-workspace"), []byte("simulated\n"), 0600); err == nil {
			if err := fixture.WriteVerified(*output); err == nil {
				o.Outcome = "succeeded"
				o.Category = "Success"
				code = 0
			}
		}
	}
	data, err := json.Marshal(o)
	if err != nil {
		_ = diag.Error(err, "fixture worker outcome marshal failed")
		return 1
	}
	if err := os.WriteFile(*result, data, 0600); err != nil {
		_ = diag.Error(err, "fixture worker termination result write failed", "path", *result)
		return 1
	}
	return code
}

// verifySource authenticates the frozen manifest before writing any simulated output.
func verifySource(image, dir, selectedType string, insecure bool) string {
	named, err := imagesource.Validate(api.BootcImageSpec{Image: image})
	if err != nil {
		return "UnsupportedConfiguration"
	}
	var auth *credentials.Auth
	if dir != "" {
		s := &corev1.Secret{Data: map[string][]byte{}}
		key := corev1.DockerConfigJsonKey
		s.Type = corev1.SecretTypeDockerConfigJson
		if selectedType == string(corev1.SecretTypeDockercfg) {
			key = corev1.DockerConfigKey
			s.Type = corev1.SecretTypeDockercfg
		} else if selectedType != string(corev1.SecretTypeDockerConfigJson) {
			return "CredentialRejected"
		}
		b, e := os.ReadFile(filepath.Join(dir, key))
		if e != nil {
			return "CredentialRejected"
		}
		s.Data[key] = b

		auth, err = credentials.Parse(s, reference.Domain(named))
		if err != nil {
			return "CredentialRejected"
		}
	}
	_, err = (imagesource.Resolver{AllowedImage: image, Insecure: insecure}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, auth)
	if err != nil {
		if err.Error() == "CredentialRejected" {
			return "CredentialRejected"
		}
		return "RegistryUnavailable"
	}
	return ""
}
