//go:build e2e

package e2e

import (
	"context"
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

func annotate(t *testing.T, obj client.Object, key, value string) {
	t.Helper()
	patch := []byte(`{"metadata":{"annotations":{"` + key + `":"` + value + `"}}}`)
	if err := env.Client.Patch(t.Context(), obj, client.RawPatch(types.MergePatchType, patch)); err != nil {
		t.Fatalf("annotate %s: %v", obj.GetName(), err)
	}
}

func parseTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("time %q: %v", s, err)
	}
	return v
}

// A positively transient registry refusal consumes the persisted AD-13 budget
// across a controller restart; correcting the source opens one fresh cycle.
func TestRetryBudgetSurvivesRestartAndReopensOnCorrection(t *testing.T) {
	env.RestoreFixtureAtEnd(t)
	good := env.AllowedImage
	bad := framework.RegistryHost(good) + ":5999/fixture:v1"
	env.DeployValues(t, env.Override(t, map[string]any{"retryLimit": 3, "source.allowedImage": bad}))

	id := runID(t)
	source := bootcImage("retry-"+id, bad)
	claim := selectedNodeClaim("retry-"+id, source.Name, env.Node(t), nil)
	create(t, source, claim)
	env.Track(t, id, source, claim)
	uid := string(claim.UID)

	before := env.WaitRecord(t, uid, env.Config.PhaseWait, "first retry scheduled", func(r state.Record) (bool, error) {
		return r.Cycle.NextRetryAt != "" && r.Cycle.AttemptsStarted == 1, nil
	})
	env.RestartController(t)
	after := env.CurrentRecord(t, uid)
	if after.Request != before.Request || after.Prime.Identity != before.Prime.Identity {
		t.Fatalf("restart changed request or prime identity: %+v -> %+v", before.Prime, after.Prime)
	}
	if before.Prime.PV != nil && !reflect.DeepEqual(before.Prime.PV, after.Prime.PV) {
		t.Fatalf("restart changed prime PV: %+v -> %+v", before.Prime.PV, after.Prime.PV)
	}
	if after.Attempt.Sequence == 1 {
		if after.Cycle.NextRetryAt != before.Cycle.NextRetryAt {
			t.Fatalf("restart moved nextRetryAt %s -> %s", before.Cycle.NextRetryAt, after.Cycle.NextRetryAt)
		}
	} else if parseTime(t, after.Attempt.StartedAt).Before(parseTime(t, before.Cycle.NextRetryAt)) {
		t.Fatalf("retry started %s before its eligible time %s", after.Attempt.StartedAt, before.Cycle.NextRetryAt)
	}

	exhausted := env.WaitRecord(t, uid, env.Config.RetryWait, "retry exhaustion", func(r state.Record) (bool, error) {
		return r.Phase == "failed" && r.Reason == "RetryExhausted" && r.Cycle.AttemptsStarted == 4, nil
	})
	if exhausted.Attempt != nil && exhausted.Attempt.Worker != nil {
		t.Fatalf("exhausted request still records worker %+v", exhausted.Attempt.Worker)
	}

	// Metadata-only edits and a forged projection do not reopen the request.
	annotate(t, source, "example.test/metadata-only", "true")
	annotate(t, claim, framework.PhaseAnnotation, "pending")
	time.Sleep(10 * time.Second)
	if r := env.CurrentRecord(t, uid); r.Cycle.Number != 1 || r.Cycle.AttemptsStarted != 4 {
		t.Fatalf("metadata-only change reopened: cycle=%d attempts=%d", r.Cycle.Number, r.Cycle.AttemptsStarted)
	}

	// Correcting the source opens one new cycle; allowing it alone does not.
	env.DeployValues(t, env.FixtureValues(t))
	patch := []byte(`{"spec":{"image":"` + good + `"}}`)
	if err := env.Client.Patch(t.Context(), source, client.RawPatch(types.MergePatchType, patch)); err != nil {
		t.Fatal(err)
	}
	corrected := env.WaitRecord(t, uid, env.Config.PhaseWait, "corrected cycle succeeds", func(r state.Record) (bool, error) {
		if r.Cycle.Number >= 2 && r.Phase == "failed" {
			return false, errorf("corrected cycle failed: %s", r.Reason)
		}
		return r.Cycle.Number == 2 && r.Phase == "succeeded", nil
	})
	if corrected.Cycle.AttemptsStarted != 1 || corrected.Attempt.Sequence != 5 || corrected.Result == nil || !corrected.Result.Verified {
		t.Fatalf("corrected cycle attempts=%d sequence=%d result=%+v", corrected.Cycle.AttemptsStarted, corrected.Attempt.Sequence, corrected.Result)
	}
	annotate(t, source, "example.test/duplicate-event", "true")
	time.Sleep(6 * time.Second)
	if r := env.CurrentRecord(t, uid); r.Phase != "succeeded" || r.Attempt.Sequence != 5 {
		t.Fatalf("successful request reopened: phase=%s sequence=%d", r.Phase, r.Attempt.Sequence)
	}
}

// Losing the protected record never authorizes fresh admission on a prime the
// controller already witnessed.
func TestMissingStateNeverReadmitsWitnessedPrime(t *testing.T) {
	id := runID(t)
	source := bootcImage("missing-"+id, "registry.invalid/unsupported:v1")
	claim := selectedNodeClaim("missing-"+id, source.Name, env.Node(t), nil)
	create(t, source, claim)
	env.Track(t, id)
	uid := string(claim.UID)
	env.WaitPhase(t, claim.Name, "failed")

	labels := client.MatchingLabels{state.Prefix + "request-uid": uid, state.Prefix + "component": "request-state"}
	env.Eventually(t, 30*time.Second, "delete protected record", func(ctx context.Context) (bool, error) {
		var cms corev1.ConfigMapList
		if err := env.Client.List(ctx, &cms, client.InNamespace(framework.SystemNamespace), labels); err != nil || len(cms.Items) != 1 {
			return false, err
		}
		cm := &cms.Items[0]
		recordUID, rv := cm.UID, cm.ResourceVersion
		done, retry, category, err := framework.DeleteOutcome(env.Client.Delete(ctx, cm, client.Preconditions{UID: &recordUID, ResourceVersion: &rv}), "")
		if !done && !retry {
			return false, errorf("%s: %w", category, err)
		}
		return done, nil
	})
	annotate(t, claim, framework.PhaseAnnotation, "pending")
	time.Sleep(10 * time.Second)

	ctx := t.Context()
	var cms corev1.ConfigMapList
	if err := env.Client.List(ctx, &cms, client.InNamespace(framework.SystemNamespace), labels); err != nil || len(cms.Items) != 0 {
		t.Fatalf("replacement protected record created: %d %v", len(cms.Items), err)
	}
	var pods corev1.PodList
	if err := env.Client.List(ctx, &pods, client.InNamespace(framework.SystemNamespace), client.MatchingLabels{state.Prefix + "request-uid": uid}); err != nil || len(pods.Items) != 0 {
		t.Fatalf("writer admitted without protected state: %d %v", len(pods.Items), err)
	}
	var primes corev1.PersistentVolumeClaimList
	if err := env.Client.List(ctx, &primes, client.InNamespace(framework.SystemNamespace), client.MatchingLabels{state.Prefix + "request-uid": uid, state.Prefix + "component": "prime"}); err != nil {
		t.Fatal(err)
	}
	if len(primes.Items) != 1 || primes.Items[0].Annotations[state.Prefix+"request-record-uid"] == "" {
		t.Fatalf("witnessed prime marker not retained: %d primes", len(primes.Items))
	}
	retireStranded(t, source, claim, &primes.Items[0])
}

// retireStranded applies the documented operator procedure to a request the
// library will not finalize: delete the exact prime, then release the claim
// finalizer under UID/resourceVersion tests, then remove the source.
func retireStranded(t *testing.T, source client.Object, claim *corev1.PersistentVolumeClaim, prime *corev1.PersistentVolumeClaim) {
	t.Helper()
	if t.Failed() {
		return
	}
	ctx := t.Context()
	if err := env.Client.Delete(ctx, claim); client.IgnoreNotFound(err) != nil {
		t.Fatal(err)
	}
	if err := env.Client.Get(ctx, client.ObjectKeyFromObject(prime), prime); err == nil {
		env.DeleteExact(t, prime)
		env.WaitGone(t, prime, 120*time.Second)
	}
	releaseClaimFinalizer(t, claim)
	if err := env.Client.Delete(ctx, source); client.IgnoreNotFound(err) != nil {
		t.Errorf("delete source %s: %v", source.GetName(), err)
	}
}
