package worker

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func vmFixture(t *testing.T) state.Record {
	t.Helper()
	r := state.New("11111111-1111-1111-1111-111111111111", state.Identity{Namespace: "tenant", Name: "claim", UID: "claim-uid"}, state.Identity{Namespace: "controller", Name: "prime", UID: "prime-uid"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.SchemaVersion = 2
	image := "quay.io/example/image@sha256:" + strings.Repeat("a", 64)
	r.Input = &state.Input{Source: state.Identity{Namespace: "tenant", Name: "source", UID: "source-uid"}, Image: image, ResolvedDigest: image, Credential: state.Credential{Mode: "anonymous"}}
	r.Attempt.Scratch = &state.Identity{Namespace: "controller", Name: "scratch", UID: "scratch-uid"}
	r.Attempt.VM = &state.VMRuntime{InvocationID: "12345678-1234-1234-1234-123456789abc", PayloadSecret: &state.Identity{Namespace: "controller", Name: "payload", UID: "payload-uid"}, Invocation: state.VMInvocation{ApplianceImage: image, BuilderImage: image, VerifierImage: image, PayloadSHA256: PayloadSHA256(), ServiceAccount: "worker", StorageClass: "ontap-san", ScratchBytes: 40 * 1024 * 1024 * 1024, OutputBytes: 20 * 1024 * 1024 * 1024, ArtifactBytes: 10 * 1024 * 1024 * 1024, DeadlineSeconds: 3600}}
	return r
}
func TestVMSelectedCredentialAndPayload(t *testing.T) {
	for _, mode := range []string{"anonymous", "default", "explicit"} {
		t.Run(mode, func(t *testing.T) {
			r := vmFixture(t)
			r.Input.Credential.Mode = mode
			r.Input.Credential.Name = "selected-default"
			if mode == "explicit" {
				r.Attempt.CredentialCopy = &state.Identity{Namespace: "controller", Name: "owned-copy", UID: "copy-uid"}
			}
			vm, err := VM(r)
			if err != nil {
				t.Fatal(err)
			}
			volumes, _, _ := unstructured.NestedSlice(vm.Object, "spec", "template", "spec", "volumes")
			secrets := []string{}
			for _, v := range volumes {
				m := v.(map[string]any)
				if s, ok := m["secret"]; ok {
					secrets = append(secrets, s.(map[string]any)["secretName"].(string))
				}
				if _, ok := m["serviceAccount"]; ok {
					t.Fatal("worker token attached")
				}
			}
			if mode == "anonymous" && len(secrets) != 0 || mode == "default" && (len(secrets) != 1 || secrets[0] != "selected-default") || mode == "explicit" && (len(secrets) != 1 || secrets[0] != "owned-copy") {
				t.Fatalf("wrong credentials: %v", secrets)
			}
			payload, err := VMPayload(r)
			if err != nil {
				t.Fatal(err)
			}
			if !PayloadSecretMatches(payload, payload.DeepCopy()) {
				t.Fatal("payload mismatch")
			}
			data := string(payload.Data["userdata"])
			if strings.Contains(data, "dnf install") || strings.Contains(data, "--log-level=debug") {
				t.Fatal("unsafe runtime bootstrap/logging")
			}
			if !strings.Contains(data, "TimeoutStartSec=3690") {
				t.Fatal("missing systemd deadline")
			}
			pod := Verifier(r)
			if len(pod.Spec.Volumes) != 2 || pod.Spec.AutomountServiceAccountToken == nil || *pod.Spec.AutomountServiceAccountToken {
				t.Fatal("verifier extra access")
			}
			for _, v := range pod.Spec.Volumes {
				if v.Secret != nil || v.PersistentVolumeClaim == nil || !v.PersistentVolumeClaim.ReadOnly {
					t.Fatal("verifier writable/credential mount")
				}
			}
		})
	}
}
func TestPayloadPairingAndContents(t *testing.T) {
	r := vmFixture(t)
	r.Attempt.VM.Invocation.PayloadSHA256 = strings.Repeat("f", 64)
	if _, err := VMPayload(r); err == nil {
		t.Fatal("changed payload adopted")
	}
	r = vmFixture(t)
	payload, _ := VMPayload(r)
	copy := payload.DeepCopy()
	copy.Data["extra"] = []byte("unexpected")
	if PayloadSecretMatches(copy, payload) {
		t.Fatal("extra payload accepted")
	}
	vm, _ := VM(r)
	encoded, err := json.Marshal(vm.Object)
	if err != nil || len(encoded) == 0 {
		t.Fatal("invalid VM JSON")
	}
}
