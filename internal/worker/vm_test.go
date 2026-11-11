package worker

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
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

func TestLegacyPayloadRemainsExactlyRenderable(t *testing.T) {
	const legacy = "301d13c654356020fc15d57c872ca1a79f056e051be5f641a2ba7ec072ebe922"
	if payloadHash("payload-legacy") != legacy {
		t.Fatal("legacy payload changed")
	}
	r := vmFixture(t)
	r.Attempt.VM.Invocation.PayloadSHA256 = legacy
	secret, err := VMPayload(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(secret.Data["userdata"]), "storageVersion") || strings.Contains(string(secret.Data["userdata"]), "sizing.py") {
		t.Fatal("legacy payload rewritten with new semantics")
	}
}

func TestFilesystemWFFCUsesFrozenGeometryAndRestrictedMount(t *testing.T) {
	r := vmFixture(t)
	profile := &storage.Profile{SourceDigest: storage.MeasuredSource, BuilderImage: storage.MeasuredBuilder, OutputMode: corev1.PersistentVolumeFilesystem, OutputClass: "fs-wffc", OutputClassUID: "output-class", ScratchClass: "ontap-san", ScratchClassUID: "scratch-class", BindingMode: storagev1.VolumeBindingWaitForFirstConsumer, SelectedNode: "node.example", OutputBytes: storage.OutputBytes, OutputDeviceBytes: storage.OutputBytes - storage.FilesystemOverhead, ScratchBytes: storage.ScratchBytes, RawBytes: storage.RawBytes}
	r.Attempt.VM.Invocation.Storage = &storage.Admission{Version: 1, Profile: profile}
	r.Input.ResolvedDigest = storage.MeasuredSource
	r.Attempt.VM.Invocation.PayloadSHA256 = payloadHash("payload-storage-v1")
	secret, err := VMPayload(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(secret.Data["userdata"]), "21474443264") {
		t.Fatal("guest capacity not supplied")
	}
	vm, err := VM(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, _ := unstructured.NestedMap(vm.Object, "spec", "template", "spec", "affinity"); !found {
		t.Fatal("placement lost")
	}
	pod := Verifier(r)
	c := pod.Spec.Containers[0]
	if pod.Spec.Affinity == nil || pod.Spec.NodeName != "" || len(c.VolumeDevices) != 1 || c.VolumeDevices[0].Name != "scratch" || len(c.VolumeMounts) != 1 || !c.VolumeMounts[0].ReadOnly || c.VolumeMounts[0].MountPath != "/output" || !pod.Spec.Volumes[1].PersistentVolumeClaim.ReadOnly {
		t.Fatal("unsafe Filesystem verifier")
	}
}

func TestRetainedStorageV1PayloadHash(t *testing.T) {
	if got := payloadHash("payload-storage-v1"); got != "574749faf2c5aa1c4a2ce8d71c7ea6835538b7df435ef9ead8f87d6ffd1c0c49" {
		t.Fatalf("retained final payload changed: %s", got)
	}
}

func TestDynamicUserdataCarriesRequestedUnknownAndSourceGeometry(t *testing.T) {
	r := vmFixture(t)
	i := &r.Attempt.VM.Invocation
	i.ApplianceImage = storage.MeasuredAppliance
	i.BuilderImage = storage.MeasuredBuilder
	i.ArtifactBytes = 0
	i.OutputBytes = 30 << 30
	i.ScratchBytes = 12 << 30
	i.Storage = &storage.Admission{Version: 2, Profile: &storage.Profile{SizingVersion: 2, ScratchClassUID: "scratch-class", BuilderImage: storage.MeasuredBuilder, OutputMode: corev1.PersistentVolumeBlock, OutputClass: "ontap-san", OutputClassUID: "output-class", BindingMode: storagev1.VolumeBindingImmediate, ScratchClass: "ontap-san", OutputBytes: i.OutputBytes, ScratchBytes: i.ScratchBytes}}
	r.Input.ResolvedDigest = "registry.example.test/custom@sha256:" + strings.Repeat("c", 64)
	secret, err := VMPayload(r)
	if err != nil {
		t.Fatal(err)
	}
	var cloud struct {
		Files []struct{ Path, Content string } `json:"write_files"`
	}
	if err = json.Unmarshal([]byte(strings.TrimPrefix(string(secret.Data["userdata"]), "#cloud-config\n")), &cloud); err != nil {
		t.Fatal(err)
	}
	for _, file := range cloud.Files {
		if file.Path == "/etc/bootc/config.json" {
			var cfg map[string]any
			if err = json.Unmarshal([]byte(file.Content), &cfg); err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]any{"storageVersion": float64(2), "requestedBytes": float64(30 << 30), "scratchBytes": float64(12 << 30), "artifactBytes": float64(0), "outputBytes": float64(0), "sourceDigest": r.Input.ResolvedDigest} {
				if cfg[key] != want {
					t.Fatalf("%s: %v", key, cfg[key])
				}
			}
			return
		}
	}
	t.Fatal("config file missing")
}
