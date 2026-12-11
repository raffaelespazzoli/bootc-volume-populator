//go:build helm

// Package helm verifies chart rendering and values validation with the helm CLI.
package helm

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

const chart = "../../charts/bootc-volume-populator"

var (
	digestA = strings.Repeat("a", 64)
	digestB = strings.Repeat("b", 64)
	base    = []string{
		"--set", "installationId=11111111-1111-1111-1111-111111111111",
		"--set", "controller.image=example.test/controller@sha256:" + digestA,
		"--set", "worker.image=example.test/converter@sha256:" + digestB,
		"--set", "storageClassName=standard",
		"--set", "trustBundleSecretName=install-trust",
	}
)

func helm(args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("helm", args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), errors.Join(err, errors.New(strings.TrimSpace(stderr.String())))
	}
	return stdout.String(), nil
}

func with(extra ...string) []string {
	return append(append([]string{}, base...), extra...)
}

func render(t *testing.T, release, namespace string, values []string) string {
	t.Helper()
	out, err := helm(append([]string{"template", release, chart, "--namespace", namespace}, values...)...)
	if err != nil {
		t.Fatalf("helm template %s: %v", release, err)
	}
	return out
}

func rejects(t *testing.T, values []string) {
	t.Helper()
	if _, err := helm(append([]string{"template", "converter", chart}, values...)...); err == nil {
		t.Fatalf("values accepted: %v", values[len(base):])
	}
}

func contains(t *testing.T, rendered string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(rendered, s) {
			t.Errorf("rendered output lacks %q", s)
		}
	}
}

func excludes(t *testing.T, rendered string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(rendered, s) {
			t.Errorf("rendered output contains %q", s)
		}
	}
}

type manifests []map[string]any

func decode(t *testing.T, rendered string) manifests {
	t.Helper()
	var docs manifests
	dec := utilyaml.NewYAMLOrJSONDecoder(strings.NewReader(rendered), 4096)
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return docs
		} else if err != nil {
			t.Fatalf("decode rendered manifests: %v", err)
		}
		if doc != nil {
			docs = append(docs, doc)
		}
	}
}

// find converts the first manifest of kind whose name satisfies match into out.
func (m manifests) find(t *testing.T, kind string, match func(name string) bool, out any) {
	t.Helper()
	for _, doc := range m {
		meta, _ := doc["metadata"].(map[string]any)
		name, _ := meta["name"].(string)
		if doc["kind"] == kind && match(name) {
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(doc, out); err != nil {
				t.Fatalf("convert %s %s: %v", kind, name, err)
			}
			return
		}
	}
	t.Fatalf("no rendered %s matched", kind)
}

func named(want string) func(string) bool { return func(n string) bool { return n == want } }

func controllerArg(t *testing.T, dep *appsv1.Deployment, flag string) string {
	t.Helper()
	for _, a := range dep.Spec.Template.Spec.Containers[0].Args {
		if v, ok := strings.CutPrefix(a, flag+"="); ok {
			return v
		}
	}
	t.Fatalf("controller args lack %s", flag)
	return ""
}

func TestDefaultValuesRequireAdministratorPrerequisites(t *testing.T) {
	if _, err := helm("template", "default", chart); err == nil {
		t.Fatal("default values unexpectedly bypassed administrator prerequisites")
	}
}

func TestLint(t *testing.T) {
	if out, err := helm(append([]string{"lint", chart}, base...)...); err != nil {
		t.Fatalf("helm lint: %v\n%s", err, out)
	}
}

func TestRejectsInvalidAndRetiredValues(t *testing.T) {
	for name, extra := range map[string][]string{
		"negative retryLimit":       {"--set", "retryLimit=-1"},
		"invalid logLevel":          {"--set", "logLevel=trace"},
		"retired appliance mode":    {"--set", "worker.mode=appliance"},
		"retired resetImage":        {"--set", "resetImage=example.test/reset@sha256:" + digestA},
		"invalid alwaysPull":        {"--set", "controller.alwaysPull=maybe"},
		"retired imagePullSecrets":  {"--set", "imagePullSecrets[0].name=pull"},
		"legacy fixture values":     {"--set", "fixture.image=x"},
		"retired authorizedSecrets": {"--set-json", `authorizedSourceSecrets=[{"namespace":"tenant","secretNames":["registry-auth"]}]`},
	} {
		t.Run(name, func(t *testing.T) { rejects(t, with(extra...)) })
	}
}

func TestAcceptsTaggedImages(t *testing.T) {
	rendered := render(t, "converter", "bootc", with(
		"--set", "controller.image=example.test/bootc-volume-populator-controller:latest",
		"--set", "worker.image=example.test/bootc-volume-populator-worker:latest"))
	excludes(t, rendered, "imagePullPolicy: Always")
}

func TestConverterMayOmitTrustBundle(t *testing.T) {
	rendered := render(t, "converter", "bootc", with("--set-string", "trustBundleSecretName="))
	excludes(t, rendered, "--trust-bundle=", "secretName: install-trust")
}

func TestConverterWiring(t *testing.T) {
	rendered := render(t, "converter", "bootc", base)
	contains(t, rendered,
		"--worker-mode=converter",
		"--worker-image=example.test/converter@sha256:",
		"--worker-entrypoint-configmap=converter-bootc-converter-entrypoint",
		"--worker-service-account=converter-bootc-worker",
		"--reset-image=example.test/controller@sha256:"+digestA,
		"--trust-bundle=/var/run/bootc-trust/ca-bundle.crt",
		"secretName: install-trust")
	excludes(t, rendered,
		"resources: [virtualmachines]",
		"imagePullSecrets:",
		"--allowed-source-image=",
		"--insecure-registry",
		"--fixture-image=",
		"--source-pull-secret-name=",
		"--worker-always-pull=",
		"imagePullPolicy: Always",
		"selected-credentials")
	for _, retired := range []*regexp.Regexp{
		regexp.MustCompile(`--(appliance|vm-appliance|candidate-|builder-archive|verifier-image)=`),
		regexp.MustCompile(`credential-revision-key|revision-key|bootc-key`),
	} {
		if retired.MatchString(rendered) {
			t.Errorf("rendered output matches retired pattern %s", retired)
		}
	}

	docs := decode(t, rendered)
	var sa corev1.ServiceAccount
	docs.find(t, "ServiceAccount", named("converter-bootc-worker"), &sa)
	if sa.Annotations["openshift.io/required-scc"] != "privileged" {
		t.Errorf("worker ServiceAccount annotations = %v, want required-scc privileged", sa.Annotations)
	}
	if sa.AutomountServiceAccountToken == nil || *sa.AutomountServiceAccountToken {
		t.Error("worker ServiceAccount must disable token automount")
	}

	var cm corev1.ConfigMap
	docs.find(t, "ConfigMap", func(n string) bool { return strings.HasSuffix(n, "-converter-entrypoint") }, &cm)
	script, ok := cm.Data["entrypoint.sh"]
	if !ok {
		t.Fatal("converter entrypoint ConfigMap lacks entrypoint.sh")
	}
	if !strings.Contains(script, "image-builder") && !strings.Contains(script, "SOURCE_IMAGE") {
		t.Error("entrypoint ConfigMap lacks the conversion script body")
	}

	var dep appsv1.Deployment
	docs.find(t, "Deployment", func(string) bool { return true }, &dep)
	var resources map[string]any
	if raw := controllerArg(t, &dep, "--worker-resources-json"); json.Unmarshal([]byte(raw), &resources) != nil || resources["requests"] == nil {
		t.Errorf("worker-resources-json is not a resources object: %q", raw)
	}
	ctrl := dep.Spec.Template.Spec.Containers[0].Image
	if worker := controllerArg(t, &dep, "--worker-image"); !strings.Contains(ctrl, "controller@") || !strings.Contains(worker, "converter@") {
		t.Errorf("expected distinct controller/worker pins: controller=%q worker=%q", ctrl, worker)
	}
	if reset := controllerArg(t, &dep, "--reset-image"); reset != ctrl {
		t.Errorf("reset-image %q must equal controller image %q", reset, ctrl)
	}
}

func TestDefaultInstallationID(t *testing.T) {
	rendered := render(t, "converter", "bootc", []string{
		"--set", "controller.image=example.test/controller@sha256:" + digestA,
		"--set", "worker.image=example.test/converter@sha256:" + digestB,
		"--set", "storageClassName=standard",
	})
	contains(t, rendered, "--installation-id=00000000-0000-4000-8000-000000000001")
}

func TestAlwaysPull(t *testing.T) {
	rendered := render(t, "converter", "bootc", with("--set", "controller.alwaysPull=true", "--set", "worker.alwaysPull=true"))
	contains(t, rendered, "imagePullPolicy: Always", "--worker-always-pull=true")
}

func TestDefaultWorkerImageIsPinnedImageBuilder(t *testing.T) {
	rendered := render(t, "converter", "bootc", []string{
		"--set", "installationId=11111111-1111-1111-1111-111111111111",
		"--set", "controller.image=example.test/controller@sha256:" + digestA,
		"--set", "storageClassName=standard",
	})
	contains(t, rendered,
		"--worker-image=ghcr.io/osbuild/image-builder-cli@sha256:bbdd6df2ae3cf0146985d3d68f8236bf34c946ba838c3b5b4000d85d3d592e02",
		"--worker-entrypoint-configmap=converter-bootc-converter-entrypoint")
}

func TestOptionalControllerFlags(t *testing.T) {
	contains(t, render(t, "converter", "bootc", with("--set", "sourcePullSecretName=registry-default")),
		"--source-pull-secret-name=registry-default")
	contains(t, render(t, "converter", "bootc", with("--set", "logLevel=debug")), "--log-level=debug")
}

func TestKindFixtureMode(t *testing.T) {
	rendered := render(t, "kind", "bootc-fixture-system", with(
		"--set", "worker.mode=fixture",
		"--set", "worker.image=localhost:5001/fixture@sha256:"+digestB,
		"--set", "source.allowedImage=localhost:5001/fixture:v1",
		"--set", "source.insecureRegistry=true",
		"--set", "storageClassName=bootc-fixture-csi",
		"--set-string", "trustBundleSecretName="))
	contains(t, rendered,
		"--worker-mode=fixture",
		"--allowed-source-image=localhost:5001/fixture:v1",
		"--insecure-registry=true")
	excludes(t, rendered, "--worker-entrypoint-configmap=", "converter-entrypoint", "--fixture-image=")
}
