package worker

import (
	"reflect"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func TestConverterPodPrivilegedShape(t *testing.T) {
	digest := "registry.test/bootc@sha256:" + strings.Repeat("a", 64)
	r := state.New("11111111-1111-1111-1111-111111111111", state.Identity{Namespace: "tenant", Name: "disk", UID: "22222222-2222-2222-2222-222222222222"}, state.Identity{Namespace: "bootc", Name: "prime", UID: "prime"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.Input = &state.Input{ResolvedDigest: digest, Credential: state.Credential{Mode: "anonymous"}}
	r.Attempt.Scratch = &state.Identity{Namespace: "bootc", Name: "scratch", UID: "scratch"}
	r.Attempt.Invocation = &state.Invocation{
		StopVersion:    1,
		Image:          "registry.test/converter@sha256:" + strings.Repeat("b", 64),
		ServiceAccount: "bootc-worker",
		WorkerMode:     ModeConverter,
		RunID:          "22222222-2222-2222-2222-222222222222",
		OutputMode:     "filesystem",
	}
	resources := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2"), corev1.ResourceMemory: resource.MustParse("8Gi")},
		Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("16Gi")},
	}
	entrypointCM := "bootc-converter-entrypoint"
	pod := ConverterPod(r, "ignored", "ignored", "", entrypointCM, resources)
	if pod.Spec.AutomountServiceAccountToken == nil || *pod.Spec.AutomountServiceAccountToken {
		t.Fatal("converter must not mount a service account token")
	}
	if len(pod.Spec.Containers) != 1 || pod.Spec.Containers[0].Name != ConverterContainerName {
		t.Fatalf("unexpected containers: %+v", pod.Spec.Containers)
	}
	c := pod.Spec.Containers[0]
	if c.SecurityContext == nil || c.SecurityContext.Privileged == nil || !*c.SecurityContext.Privileged {
		t.Fatal("converter must be privileged")
	}
	if c.Image != r.Attempt.Invocation.Image {
		t.Fatalf("image=%q", c.Image)
	}
	if !reflect.DeepEqual(c.Command, ConverterEntrypointCommand()) {
		t.Fatalf("command=%v", c.Command)
	}
	foundEntrypoint := false
	for _, m := range c.VolumeMounts {
		if m.Name == ConverterEntrypointVolume && m.MountPath == ConverterEntrypointMountPath && m.ReadOnly {
			foundEntrypoint = true
		}
	}
	if !foundEntrypoint {
		t.Fatalf("entrypoint mount missing: %+v", c.VolumeMounts)
	}
	foundEntrypointVol := false
	for _, v := range pod.Spec.Volumes {
		if v.Name == ConverterEntrypointVolume && v.ConfigMap != nil && v.ConfigMap.Name == entrypointCM {
			foundEntrypointVol = true
		}
	}
	if !foundEntrypointVol {
		t.Fatalf("entrypoint volume missing: %+v", pod.Spec.Volumes)
	}
	foundSource, foundRun := false, false
	for _, env := range c.Env {
		if env.Name == "SOURCE_IMAGE" && env.Value == digest {
			foundSource = true
		}
		if env.Name == "RUN_ID" && env.Value == r.Attempt.Invocation.RunID {
			foundRun = true
		}
		if env.Name == "REGISTRY_AUTH_FILE" {
			t.Fatal("converter must not set REGISTRY_AUTH_FILE; entrypoint merges --authfile mounts")
		}
	}
	if !foundSource || !foundRun {
		t.Fatalf("missing source/run env: %+v", c.Env)
	}
	desired := DesiredPod(r, ModeConverter, "ignored", "ignored", "", entrypointCM, resources)
	if !ConverterMatches(pod, desired) {
		t.Fatal("converter pod must match its desired shape")
	}
	if WorkerContainerName(ModeConverter) != ConverterContainerName {
		t.Fatal("converter container name mismatch")
	}
	r.Attempt.TrustBundle = &state.Identity{Namespace: "bootc", Name: "trust-secret", UID: "trust"}
	withTrust := ConverterPod(r, "ignored", "ignored", "", entrypointCM, resources)
	foundTrust := false
	for _, m := range withTrust.Spec.Containers[0].VolumeMounts {
		if m.Name == "trust" && m.MountPath == "/var/run/bootc-trust" {
			foundTrust = true
		}
	}
	if !foundTrust || !ConverterMatches(withTrust, DesiredPod(r, ModeConverter, "ignored", "ignored", "", entrypointCM, resources)) {
		t.Fatal("trust bundle mount missing or mismatched")
	}
	r.Input.Credential = state.Credential{Mode: "anonymous"}
	anonymous := ConverterPod(r, "ignored", "ignored", "install-default", entrypointCM, resources)
	for _, m := range anonymous.Spec.Containers[0].VolumeMounts {
		if strings.HasPrefix(m.Name, "credentials-") {
			t.Fatalf("anonymous must not mount credentials: %+v", anonymous.Spec.Containers[0].VolumeMounts)
		}
	}
	r.Input.Credential = state.Credential{Mode: "default", Namespace: "bootc", Name: "install-default", Type: string(corev1.SecretTypeDockerConfigJson)}
	selectedDefault := ConverterPod(r, "ignored", "ignored", "install-default", entrypointCM, resources)
	foundDefault := false
	for _, m := range selectedDefault.Spec.Containers[0].VolumeMounts {
		if m.Name == "credentials-default" && m.MountPath == "/var/run/bootc-credentials/default" {
			foundDefault = true
		}
	}
	if !foundDefault {
		t.Fatalf("default selection must mount the install default: %+v", selectedDefault.Spec.Containers[0].VolumeMounts)
	}
}

func TestConverterPodBlockDevice(t *testing.T) {
	r := state.New("11111111-1111-1111-1111-111111111111", state.Identity{Namespace: "tenant", Name: "disk", UID: "22222222-2222-2222-2222-222222222222"}, state.Identity{Namespace: "bootc", Name: "prime", UID: "prime"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.Input = &state.Input{ResolvedDigest: "registry.test/bootc@sha256:" + strings.Repeat("a", 64)}
	r.Attempt.Scratch = &state.Identity{Namespace: "bootc", Name: "scratch", UID: "scratch"}
	r.Attempt.Invocation = &state.Invocation{
		StopVersion: 1,
		Image:       "registry.test/converter@sha256:" + strings.Repeat("b", 64),
		OutputMode:  "block",
		RunID:       "22222222-2222-2222-2222-222222222222",
	}
	pod := ConverterPod(r, "img", "sa", "", "bootc-converter-entrypoint", corev1.ResourceRequirements{})
	c := pod.Spec.Containers[0]
	if len(c.VolumeDevices) != 1 || c.VolumeDevices[0].DevicePath != "/var/block/output" {
		t.Fatalf("expected block device mount: %+v", c.VolumeDevices)
	}
	for _, m := range c.VolumeMounts {
		if m.Name == "output" {
			t.Fatal("block mode must not filesystem-mount output")
		}
	}
}
