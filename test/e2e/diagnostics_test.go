//go:build e2e

package e2e

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

const preserveAnnotation = "diagnostics.example/preserve"

// projected waits until the original PVC projects the record's phase/stage/reason.
func projected(t *testing.T, claim string, r state.Record) *corev1.PersistentVolumeClaim {
	t.Helper()
	var pvc corev1.PersistentVolumeClaim
	env.Eventually(t, env.Config.PhaseWait, "projection of "+r.Phase+"/"+r.Reason, func(ctx context.Context) (bool, error) {
		if err := env.Client.Get(ctx, client.ObjectKey{Namespace: framework.TenantNamespace, Name: claim}, &pvc); err != nil {
			return false, err
		}
		a := pvc.Annotations
		return a[state.Prefix+"phase"] == r.Phase && a[state.Prefix+"stage"] == r.Stage && a[state.Prefix+"reason"] == r.Reason, nil
	})
	return &pvc
}

// populationEvents returns provider transition events with reason for the claim UID.
func populationEvents(ctx context.Context, uid, reason string) ([]corev1.Event, error) {
	var list corev1.EventList
	if err := env.Client.List(ctx, &list, client.InNamespace(framework.TenantNamespace)); err != nil {
		return nil, err
	}
	var out []corev1.Event
	for _, e := range list.Items {
		if string(e.InvolvedObject.UID) == uid && e.Source.Component == "bootc-volume-populator" && e.Reason == reason {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UID < out[j].UID })
	return out, nil
}

// assertEventsStable waits for exactly want single-count events, then checks
// that unchanged observations add no further events.
func assertEventsStable(t *testing.T, uid, reason string, want int) {
	t.Helper()
	var before []corev1.Event
	env.Eventually(t, env.Config.PhaseWait, "population events", func(ctx context.Context) (bool, error) {
		events, err := populationEvents(ctx, uid, reason)
		if err != nil {
			return false, err
		}
		if len(events) > want {
			return false, errorf("%d %s events, want %d", len(events), reason, want)
		}
		before = events
		return len(events) == want, nil
	})
	time.Sleep(12 * time.Second)
	after, err := populationEvents(t.Context(), uid, reason)
	if err != nil {
		t.Fatal(err)
	}
	key := func(events []corev1.Event) []string {
		var k []string
		for _, e := range events {
			if e.Count != 1 {
				t.Errorf("event %s repeated %d times", e.Name, e.Count)
			}
			k = append(k, string(e.UID))
		}
		return k
	}
	if !reflect.DeepEqual(key(before), key(after)) {
		t.Fatalf("unchanged request emitted events: %v -> %v", key(before), key(after))
	}
}

// TestDiagnosticsProjectionAndCanaries covers a missing default credential,
// forged-projection repair, event idempotency, default-credential success,
// complete-byte readback and credential canaries. Conversion is simulated.
func TestDiagnosticsProjectionAndCanaries(t *testing.T) {
	env.RestoreFixtureAtEnd(t)
	env.ProtectSecretsDuring(t)
	id := runID(t)
	node := env.Node(t)
	keep := map[string]string{preserveAnnotation: "yes"}

	env.DeployValues(t, env.Override(t, map[string]any{"sourcePullSecretName": "diagnostics-" + id + "-absent"}))
	missingSource := bootcImage("diagnostics-"+id+"-missing", env.AllowedImage)
	missing := selectedNodeClaim(missingSource.Name, missingSource.Name, node, keep)
	create(t, missingSource, missing)
	env.Track(t, id, missingSource, missing)
	uid := string(missing.UID)
	failed := env.WaitRecord(t, uid, env.Config.PhaseWait, "missing default fails preflight", func(r state.Record) (bool, error) {
		return r.Phase == "failed", nil
	})
	if failed.Stage != "preflight" || failed.Reason != "CredentialUnavailable" || failed.Failure == nil || failed.Failure.Stage != "preflight" ||
		failed.Attempt == nil || failed.Attempt.Ordinal != 1 || failed.Attempt.Worker != nil {
		t.Fatalf("missing default: stage=%s reason=%s failure=%+v attempt=%+v", failed.Stage, failed.Reason, failed.Failure, failed.Attempt)
	}
	projected(t, missing.Name, failed)
	assertEventsStable(t, uid, "CredentialUnavailable", 1)

	// Tenant-forged readiness and stale fields are repaired from protected state.
	patch := []byte(`{"metadata":{"annotations":{"` + framework.PhaseAnnotation + `":"succeeded","` + state.Prefix + `next-retry-at":"forged"}}}`)
	if err := env.Client.Patch(t.Context(), missing, client.RawPatch(types.MergePatchType, patch)); err != nil {
		t.Fatal(err)
	}
	repaired := projected(t, missing.Name, failed)
	if _, ok := repaired.Annotations[state.Prefix+"next-retry-at"]; ok {
		t.Fatal("forged next-retry-at survived repair")
	}
	if repaired.Annotations[preserveAnnotation] != "yes" {
		t.Fatal("unrelated annotation lost during repair")
	}
	assertEventsStable(t, uid, "CredentialUnavailable", 2)

	// A default credential carrying a canary succeeds without leaking it.
	secretCanary := canary(t, "diagnostic-canary-")
	registry, _, _ := strings.Cut(env.AllowedImage, "/")
	auth := base64.StdEncoding.EncodeToString([]byte("diagnostic:" + secretCanary))
	config, err := json.Marshal(map[string]any{"auths": map[string]any{registry: map[string]string{"auth": auth}}})
	if err != nil {
		t.Fatal(err)
	}
	secretName := "diagnostics-" + id
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: secretName, Namespace: framework.SystemNamespace}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: config}}
	create(t, secret)
	env.Track(t, id, secret)
	env.DeployValues(t, env.Override(t, map[string]any{"sourcePullSecretName": secretName}))
	goodSource := bootcImage("diagnostics-"+id+"-success", env.AllowedImage)
	good := selectedNodeClaim(goodSource.Name, goodSource.Name, node, keep)
	create(t, goodSource, good)
	env.Track(t, id, goodSource, good)
	succeeded := env.WaitRecord(t, string(good.UID), env.Config.PhaseWait, "default credential succeeds", func(r state.Record) (bool, error) {
		if r.Phase == "failed" {
			return false, errorf("failed: %s", r.Reason)
		}
		return r.Phase == "succeeded", nil
	})
	projected(t, good.Name, succeeded)
	if c := succeeded.Input.Credential; c.Mode != "default" || c.Name != secretName {
		t.Fatalf("credential selection %+v, want default %s", c, secretName)
	}
	if succeeded.Stage != "complete" || succeeded.Reason != "Succeeded" || succeeded.Result == nil || !succeeded.Result.Verified {
		t.Fatalf("success stage=%s reason=%s result=%+v", succeeded.Stage, succeeded.Reason, succeeded.Result)
	}
	// Exact-length/hash readback also proves the canary is absent from the disk.
	env.Readback(t, good.Name)
	assertNoCanaries(t, []string{secretCanary, auth})
}
