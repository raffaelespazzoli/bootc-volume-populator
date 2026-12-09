package state

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestReservationSurvivesSerialization(t *testing.T) {
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "claim-uid"}, Identity{"controller", "prime", "prime-uid"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(r)
	resumed, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := resumed.Reserve(); err != nil {
		t.Fatal(err)
	}
	if resumed.Cycle.AttemptsStarted != 1 || resumed.NextAttemptSequence != 2 {
		t.Fatal("restart reset/charged budget")
	}
	if resumed.Stage != "preflight" || resumed.Reason != "Pending" {
		t.Fatal("initial reservation mislabeled preflight")
	}
	resumed.Fail("InvalidSource")
	if resumed.Failure.Stage != "preflight" {
		t.Fatal("preflight failure lost its stage")
	}
	if err := resumed.Validate(); err != nil {
		t.Fatal(err)
	}
	if resumed.Cleanup.Prime != "retained" || resumed.Cleanup.Finalizer != "retained" {
		t.Fatal("library obligations lost")
	}
}
func TestFailClosedRecords(t *testing.T) {
	base := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "claim-uid"}, Identity{"controller", "prime", "prime-uid"})
	for _, mutate := range []func(*Record){func(r *Record) { r.SchemaVersion = 3 }, func(r *Record) { r.Cycle.RetryLimit = 3 }, func(r *Record) { r.Phase = "succeeded" }, func(r *Record) { r.Request.UID = "" }, func(r *Record) { r.Cleanup.Prime = "unknown" }, func(r *Record) { r.NextAttemptSequence = 0 }} {
		r := base
		mutate(&r)
		data, _ := json.Marshal(r)
		if _, err := Decode(data); err == nil {
			t.Fatalf("accepted invalid record: %s", data)
		}
	}
	if Name("worker", "i", "ns", "uid", 1) == Name("worker", "i", "ns", "uid", 2) {
		t.Fatal("attempt name reused")
	}
	if Name("request", "i", "ns", "uid", 0) == Name("request", "i", "other", "uid", 0) {
		t.Fatal("namespace identity lost")
	}
}

func TestObservationSchemaFailsClosed(t *testing.T) {
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "uid"}, Identity{"control", "prime", "prime"})
	r.InputObservation = &InputObservation{Source: SourceObservation{State: "present", Namespace: "tenant", Name: "source", UID: "source", Image: "registry.test/image:v1"}, Selection: SelectionObservation{Mode: "anonymous"}, Credential: CredentialObservation{State: "anonymous"}, ObservedAt: "2026-11-09T00:00:00Z"}
	data, _ := json.Marshal(r)
	if _, err := Decode(data); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(map[string]interface{}){
		func(o map[string]interface{}) { delete(o["source"].(map[string]interface{}), "state") },
		func(o map[string]interface{}) { delete(o["selection"].(map[string]interface{}), "defaultSecretName") },
		func(o map[string]interface{}) { o["selection"].(map[string]interface{})["mode"] = "explicit" },
		func(o map[string]interface{}) { o["credential"].(map[string]interface{})["state"] = "unknown" },
	} {
		var obj map[string]interface{}
		json.Unmarshal(data, &obj)
		change(obj["inputObservation"].(map[string]interface{}))
		bad, _ := json.Marshal(obj)
		if _, err := Decode(bad); err != ErrRecovery {
			t.Fatal("malformed observation accepted")
		}
	}
}

func TestWorkerAndResetImagesAcceptTags(t *testing.T) {
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "uid"}, Identity{"control", "prime", "prime"})
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.Retry = &Retry{Version: 1, ResetImage: "quay.io/example/controller:latest", ServiceAccount: "worker"}
	r.Cycle.RetryLimit = 3
	r.Attempt.Invocation = &Invocation{Image: "quay.io/example/worker:latest", ServiceAccount: "worker", StorageClass: "standard", WorkerMode: "converter"}
	if err := r.Validate(); err != nil {
		t.Fatalf("tagged worker/reset images rejected: %v", err)
	}
	r.Attempt.Invocation.Image = "bad"
	if err := r.Validate(); err == nil || !errors.Is(err, ErrRecovery) {
		t.Fatalf("invalid worker image accepted: %v", err)
	}
}

func TestAcceptedInputRequiresPresentObservedSource(t *testing.T) {
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "uid"}, Identity{"control", "prime", "prime"})
	r.Reserve()
	r.Input = &Input{Source: Identity{"tenant", "source", "source"}, Image: "registry.test/image:v1", ResolvedDigest: "registry.test/image@sha256:" + strings.Repeat("a", 64), Credential: Credential{Mode: "anonymous"}}
	r.InputObservation = &InputObservation{Source: SourceObservation{State: "present", Namespace: "tenant", Name: "source", UID: "source", Image: r.Input.Image}, Selection: SelectionObservation{Mode: "anonymous"}, Credential: CredentialObservation{State: "anonymous"}, ObservedAt: r.Attempt.StartedAt}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"missing", "invalid", "inaccessible"} {
		r.InputObservation.Source.State = status
		data, _ := json.Marshal(r)
		if _, err := Decode(data); err != ErrRecovery {
			t.Fatalf("accepted %s source", status)
		}
	}
}
