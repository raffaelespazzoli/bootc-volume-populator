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
