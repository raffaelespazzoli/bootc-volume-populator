package worker

import (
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
	pod := ConverterPod(r, "ignored", "ignored", resources)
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
	foundSource, foundRun := false, false
	for _, env := range c.Env {
		if env.Name == "SOURCE_IMAGE" && env.Value == digest {
			foundSource = true
		}
		if env.Name == "RUN_ID" && env.Value == r.Attempt.Invocation.RunID {
			foundRun = true
		}
	}
	if !foundSource || !foundRun {
		t.Fatalf("missing source/run env: %+v", c.Env)
	}
	desired := DesiredPod(r, ModeConverter, "ignored", "ignored", resources)
	if !ConverterMatches(pod, desired) {
		t.Fatal("converter pod must match its desired shape")
	}
	if WorkerContainerName(ModeConverter) != ConverterContainerName {
		t.Fatal("converter container name mismatch")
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
	pod := ConverterPod(r, "img", "sa", corev1.ResourceRequirements{})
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
