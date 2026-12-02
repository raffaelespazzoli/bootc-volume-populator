package state

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
)

func vmRecord(t *testing.T) Record {
	t.Helper()
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "claim-uid"}, Identity{"controller", "prime", "prime-uid"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.SchemaVersion = 2
	image := "quay.io/example/image@sha256:" + strings.Repeat("a", 64)
	r.Attempt.VM = &VMRuntime{InvocationID: "12345678-1234-1234-1234-123456789abc", Invocation: VMInvocation{ApplianceImage: image, BuilderImage: image, VerifierImage: image, PayloadSHA256: strings.Repeat("b", 64), ServiceAccount: "worker", StorageClass: "ontap-san", ScratchBytes: 40 * 1024 * 1024 * 1024, OutputBytes: 20 * 1024 * 1024 * 1024, ArtifactBytes: 10 * 1024 * 1024 * 1024, DeadlineSeconds: 3600}}
	return r
}
func TestVMRecordPreservesVersionAndFailsClosed(t *testing.T) {
	r := vmRecord(t)
	data, _ := json.Marshal(r)
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != 2 || got.Attempt.VM.InvocationID != r.Attempt.VM.InvocationID || got.Cycle.AttemptsStarted != 1 {
		t.Fatal("state lost")
	}
	for name, mutate := range map[string]func(*Record){
		"v1-cannot-carry-vm":                 func(r *Record) { r.SchemaVersion = 1 },
		"missing-invocation":                 func(r *Record) { r.Attempt.VM = nil },
		"wrong-storage":                      func(r *Record) { r.Attempt.VM.Invocation.StorageClass = "Invalid_Class" },
		"verifier-before-cessation":          func(r *Record) { r.Attempt.VM.Verifier = &Identity{"controller", "verifier", "v"} },
		"cessation-without-observed-writers": func(r *Record) { r.Attempt.VM.WritersStoppedAt = r.Attempt.StartedAt },
		"mixed-pod-invocation": func(r *Record) {
			r.Attempt.Invocation = &Invocation{Image: r.Attempt.VM.Invocation.ApplianceImage, ServiceAccount: "worker", StorageClass: "ontap-san"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := vmRecord(t)
			mutate(&r)
			data, _ := json.Marshal(r)
			if _, err := Decode(data); err == nil {
				t.Fatal("accepted unsafe VM state")
			}
		})
	}
}

func TestVMRecordRequiresCreateIntentForWorker(t *testing.T) {
	r := vmRecord(t)
	r.Attempt.VM.CreateRequestedAt = r.Attempt.StartedAt
	r.Input = &Input{Source: Identity{"tenant", "source", "source-uid"}, Image: r.Attempt.VM.Invocation.ApplianceImage, ResolvedDigest: r.Attempt.VM.Invocation.ApplianceImage, Credential: Credential{Mode: "anonymous"}}
	r.Attempt.Scratch = &Identity{"controller", "scratch", "scratch-uid"}
	r.Attempt.VM.PayloadSecret = &Identity{"controller", "payload", "payload-uid"}
	r.Attempt.Worker = &Identity{"controller", "worker", "worker-uid"}
	r.Attempt.State = "running"
	data, _ := json.Marshal(r)
	if _, err := Decode(data); err != nil {
		t.Fatal("valid control", err)
	}
	var wire map[string]any
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	delete(wire["attempt"].(map[string]any)["vm"].(map[string]any), "createRequestedAt")
	data, _ = json.Marshal(wire)
	if _, err := Decode(data); err == nil {
		t.Fatal("worker accepted without durable deadline origin")
	}
}

func TestRejectedStorageAdmissionSurvivesDecodeWithoutWorkerAuthority(t *testing.T) {
	r := vmRecord(t)
	r.Attempt.VM.Invocation.Storage = &storage.Admission{Version: 1, Failure: &storage.Failure{Reason: "InsufficientCapacity", Volume: "scratch", RequiredBytes: storage.ScratchBytes, AvailableBytes: 1}}
	r.Fail("InsufficientCapacity")
	data, _ := json.Marshal(r)
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attempt.VM.Invocation.Storage.Failure.AvailableBytes != 1 || got.Cycle.AttemptsStarted != 1 {
		t.Fatal("rejection or budget lost")
	}
	r.Input = &Input{Source: Identity{"tenant", "source", "uid"}, Image: storage.MeasuredSource, ResolvedDigest: storage.MeasuredSource, Credential: Credential{Mode: "anonymous"}}
	data, _ = json.Marshal(r)
	if _, err := Decode(data); err == nil {
		t.Fatal("rejected admission accepted input")
	}
}
