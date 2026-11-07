package state

import (
	"encoding/json"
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
	resumed.Fail("InvalidSource")
	if err := resumed.Validate(); err != nil {
		t.Fatal(err)
	}
	if resumed.Cleanup.Prime != "retained" || resumed.Cleanup.Finalizer != "retained" {
		t.Fatal("library obligations lost")
	}
}
func TestFailClosedRecords(t *testing.T) {
	base := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "claim-uid"}, Identity{"controller", "prime", "prime-uid"})
	for _, mutate := range []func(*Record){func(r *Record) { r.SchemaVersion = 2 }, func(r *Record) { r.Cycle.RetryLimit = 3 }, func(r *Record) { r.Phase = "succeeded" }, func(r *Record) { r.Request.UID = "" }, func(r *Record) { r.Cleanup.Prime = "unknown" }, func(r *Record) { r.NextAttemptSequence = 0 }} {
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
