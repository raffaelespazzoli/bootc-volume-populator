package state

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func retryRecord(limit int) Record {
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "uid"}, Identity{"control", "prime", "prime"})
	r.Retry = &Retry{Version: 1, ResetImage: "registry.test/reset@sha256:" + strings.Repeat("a", 64), ServiceAccount: "worker"}
	r.Cycle.RetryLimit = limit
	return r
}
func roundtrip(t *testing.T, r Record) Record {
	t.Helper()
	b, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	r, e = Decode(b)
	if e != nil {
		t.Fatalf("decode: %v: %s", e, b)
	}
	return r
}

func TestRetryBudgetDeadlineAndRestart(t *testing.T) {
	for _, limit := range []int{0, 3, 5} {
		r := retryRecord(limit)
		now := time.Date(2026, 11, 14, 12, 0, 0, 987654321, time.UTC)
		if e := r.ReserveAt(now); e != nil {
			t.Fatal(e)
		}
		for ordinal := 1; ordinal <= limit+1; ordinal++ {
			r.FailAt("RegistryUnavailable", now)
			r = roundtrip(t, r)
			deadline := r.Cycle.NextRetryAt
			r.FailAt("RegistryUnavailable", now.Add(time.Hour))
			if deadline != r.Cycle.NextRetryAt {
				t.Fatal("duplicate moved deadline")
			}
			if ordinal == limit+1 {
				if !r.Cycle.Terminal || r.Reason != "RetryExhausted" || deadline != "" {
					t.Fatal("budget not exhausted")
				}
				break
			}
			eligible, _ := time.Parse(time.RFC3339, deadline)
			if eligible.Sub(now) != []time.Duration{30 * time.Second, 2 * time.Minute, 5 * time.Minute, 5 * time.Minute, 5 * time.Minute}[ordinal-1] {
				t.Fatal("delay mismatch")
			}
			if r.Advance(eligible.Add(-time.Nanosecond), nil, limit) == nil {
				t.Fatal("early reservation")
			}
			r.Cleanup.Scratch = "pending"
			if r.Advance(eligible, nil, limit) == nil {
				t.Fatal("cleanup consumed reservation")
			}
			r.Cleanup.Scratch = "not-created"
			if e := r.Advance(eligible, nil, 999); e != nil {
				t.Fatal(e)
			}
			if r.Cycle.RetryLimit != limit || r.Cycle.AttemptsStarted != ordinal+1 || r.Attempt.Sequence != ordinal+1 {
				t.Fatal("budget changed")
			}
			now = eligible
			r = roundtrip(t, r)
		}
	}
}

func TestCorrectionConsumedOnceAndOutputProtected(t *testing.T) {
	r := retryRecord(0)
	now := time.Date(2026, 11, 14, 12, 0, 0, 987654321, time.UTC)
	_ = r.ReserveAt(now)
	r.InputObservation = &InputObservation{Source: SourceObservation{State: "present", Namespace: "tenant", Name: "source", UID: "source", Image: "registry.test/image:v1"}, Selection: SelectionObservation{Mode: "anonymous"}, Credential: CredentialObservation{State: "anonymous"}, ObservedAt: now.Format(time.RFC3339)}
	r.FailAt("InvalidSource", now)
	changed := *r.InputObservation
	changed.ObservedAt = now.Add(time.Hour).Format(time.RFC3339)
	if Corrected(r.InputObservation, &changed) {
		t.Fatal("timestamp correction")
	}
	changed.Source.Image = "registry.test/image:v2"
	if e := r.Advance(now, &changed, 3); e != nil {
		t.Fatal(e)
	}
	if r.Cycle.Number != 2 || r.Cycle.AttemptsStarted != 1 || r.Attempt.Sequence != 2 {
		t.Fatal("bad cycle")
	}
	r.InputObservation = &changed
	r.FailAt("InvalidSource", now)
	if r.Advance(now, &changed, 3) == nil {
		t.Fatal("duplicate correction")
	}
	r.Result = &Result{Verified: true}
	changed.Source.Image = "registry.test/image:v3"
	if r.Advance(now, &changed, 3) == nil {
		t.Fatal("reopened verified output")
	}
}

func TestCredentialProjectionExcludesMetadataAndRejectsKeyChange(t *testing.T) {
	secret := "auth"
	a := &InputObservation{Source: SourceObservation{State: "present", Namespace: "tenant", Name: "source", UID: "source", Image: "registry.test/image:v1", PullSecretName: &secret}, Selection: SelectionObservation{Mode: "explicit"}, Credential: CredentialObservation{State: "present", Namespace: "tenant", Name: secret, UID: "secret", ResourceVersion: "1", FingerprintKeyID: "11111111-1111-1111-1111-111111111111", FingerprintKeyCheck: strings.Repeat("a", 64), ChangeToken: strings.Repeat("b", 64)}, ObservedAt: "2026-11-14T12:00:00Z"}
	b := *a
	b.Credential.ResourceVersion = "2"
	unusedDefault := "unselected-default"
	b.Selection.DefaultSecretName = &unusedDefault
	if Corrected(a, &b) {
		t.Fatal("metadata reopened")
	}
	b.Credential.ChangeToken = strings.Repeat("c", 64)
	if !Corrected(a, &b) {
		t.Fatal("content did not reopen")
	}
	b.Credential.FingerprintKeyCheck = strings.Repeat("d", 64)
	if Corrected(a, &b) {
		t.Fatal("key replacement reopened")
	}
	b.Credential = CredentialObservation{State: "inaccessible", Namespace: "tenant", Name: secret}
	if Corrected(a, &b) {
		t.Fatal("inaccessible reopened")
	}
}

func TestUnresetOutputSurvivesInterveningPreflightFailure(t *testing.T) {
	r := retryRecord(3)
	now := time.Now().UTC()
	_ = r.ReserveAt(now)
	r.Attempt.Worker = &Identity{"control", "worker", "worker"}
	r.Attempt.WritersStoppedAt = now.Format(time.RFC3339)
	r.FailAt("WorkerInterrupted", now)
	r.Cleanup.Worker = "complete"
	now = now.Add(30 * time.Second)
	if e := r.Advance(now, nil, 3); e != nil {
		t.Fatal(e)
	}
	r.FailAt("RegistryUnavailable", now)
	now = now.Add(2 * time.Minute)
	if e := r.Advance(now, nil, 3); e != nil {
		t.Fatal(e)
	}
	if r.Retry.OutputOwner == nil || r.Retry.OutputOwner.Attempt.Sequence != 1 || r.Attempt.Sequence != 3 {
		t.Fatal("preflight failure lost dirty output")
	}
}
