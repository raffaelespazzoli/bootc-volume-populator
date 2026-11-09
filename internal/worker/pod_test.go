package worker

import (
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
)

func TestFrozenInvocationAndIsolation(t *testing.T) {
	r := state.New("11111111-1111-1111-1111-111111111111", state.Identity{Namespace: "tenant", Name: "claim", UID: "claim-uid"}, state.Identity{Namespace: "control", Name: "prime", UID: "prime-uid"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.Input = &state.Input{ResolvedDigest: "registry.test/fixture@sha256:abc"}
	r.Attempt.Scratch = &state.Identity{Namespace: "control", Name: "scratch", UID: "scratch-uid"}
	expected := Pod(r, "registry.test/worker@sha256:abc", "worker")
	if !Matches(expected.DeepCopy(), expected) {
		t.Fatal("valid invocation rejected")
	}
	wrong := expected.DeepCopy()
	wrong.Spec.Volumes[0].PersistentVolumeClaim.ClaimName = "victim"
	if Matches(wrong, expected) {
		t.Fatal("unrelated output accepted")
	}
	wrong = expected.DeepCopy()
	wrong.Spec.Containers[0].Args[1] = "changed"
	if Matches(wrong, expected) {
		t.Fatal("mutable source accepted")
	}
	wrong = expected.DeepCopy()
	wrong.Spec.AutomountServiceAccountToken = ptr(true)
	if Matches(wrong, expected) {
		t.Fatal("API token accepted")
	}
	wrong = expected.DeepCopy()
	wrong.Spec.HostPID = true
	if Matches(wrong, expected) {
		t.Fatal("host namespace accepted")
	}
}

func TestSelectedCredentialMountIsReadOnlyAndExact(t *testing.T) {
	r := state.New("11111111-1111-1111-1111-111111111111", state.Identity{Namespace: "tenant", Name: "claim", UID: "claim"}, state.Identity{Namespace: "control", Name: "prime", UID: "prime"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.Attempt.Scratch = &state.Identity{Namespace: "control", Name: "scratch", UID: "scratch"}
	for _, mode := range []string{"anonymous", "explicit", "default"} {
		r.Input = &state.Input{ResolvedDigest: "registry.test/fixture@sha256:abc", Credential: state.Credential{Mode: mode, Name: "selected", Type: "kubernetes.io/dockerconfigjson"}}
		pod := Pod(r, "image", "worker")
		count := 2
		if mode != "anonymous" {
			count = 3
		}
		if len(pod.Spec.Volumes) != count {
			t.Fatal("unexpected mount count")
		}
		if mode == "anonymous" {
			continue
		}
		items := pod.Spec.Volumes[2].Secret.Items
		if len(items) != 1 || items[0].Key != ".dockerconfigjson" || items[0].Path != ".dockerconfigjson" {
			t.Fatal("extra Secret data can be projected")
		}
		mount := pod.Spec.Containers[0].VolumeMounts[2]
		if !mount.ReadOnly {
			t.Fatal("writable credential mount")
		}
		expected := "selected"
		if mode == "explicit" {
			expected = state.Name("credentials", r.InstallationID, r.Request.Namespace, r.Request.UID, 1)
		}
		if pod.Spec.Volumes[2].Secret.SecretName != expected {
			t.Fatal("wrong selected secret")
		}
		for _, mutate := range []func(){func() { pod.Spec.Containers[0].VolumeMounts[2].ReadOnly = false }, func() { pod.Spec.Volumes[2].Secret.SecretName = "unrelated" }} {
			expectedPod := Pod(r, "image", "worker")
			pod = expectedPod.DeepCopy()
			mutate()
			if Matches(pod, expectedPod) {
				t.Fatal("credential mount mutation accepted")
			}
		}
	}
}
