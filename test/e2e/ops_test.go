//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

// FixtureValues returns a fresh, mutable copy of the kind fixture chart values.
func (e *Env) FixtureValues(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(e.Config.Values())
	if err != nil {
		t.Fatalf("read fixture values: %v", err)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decode fixture values: %v", err)
	}
	return v
}

// Override returns fixture values with dotted-path overrides applied.
func (e *Env) Override(t *testing.T, overrides map[string]any) map[string]any {
	t.Helper()
	v := e.FixtureValues(t)
	for path, value := range overrides {
		if err := framework.SetValue(v, path, value); err != nil {
			t.Fatalf("override %s: %v", path, err)
		}
	}
	return v
}

// DeployValues upgrades the release with the given values and waits for the controller.
func (e *Env) DeployValues(t *testing.T, values map[string]any) {
	t.Helper()
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "values.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.deployFile(t.Context(), path); err != nil {
		t.Fatalf("deploy overridden values: %v", err)
	}
}

// RestoreFixtureAtEnd redeploys the fixture values after the test. Register it
// before Track so it runs after diagnostics and resource cleanup.
func (e *Env) RestoreFixtureAtEnd(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := e.Deploy(ctx); err != nil {
			t.Errorf("restore fixture deployment: %v", err)
		}
	})
}

// RestartController performs a rollout restart and waits for the new Pod.
func (e *Env) RestartController(t *testing.T) {
	t.Helper()
	patch := []byte(`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":"` + time.Now().UTC().Format(time.RFC3339Nano) + `"}}}}}`)
	d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: framework.SystemNamespace, Name: controllerDeployment}}
	if err := e.Client.Patch(t.Context(), d, client.RawPatch(types.StrategicMergePatchType, patch)); err != nil {
		t.Fatalf("restart controller: %v", err)
	}
	if err := e.waitControllerReady(t.Context()); err != nil {
		t.Fatalf("controller rollout: %v", err)
	}
}

// ScaleController sets controller replicas; scaling to zero waits until no controller Pod remains.
func (e *Env) ScaleController(t *testing.T, replicas int32) {
	t.Helper()
	ctx := t.Context()
	var d appsv1.Deployment
	if err := e.Client.Get(ctx, client.ObjectKey{Namespace: framework.SystemNamespace, Name: controllerDeployment}, &d); err != nil {
		t.Fatal(err)
	}
	patch := []byte(`{"spec":{"replicas":` + strconv.Itoa(int(replicas)) + `}}`)
	if err := e.Client.Patch(ctx, &d, client.RawPatch(types.MergePatchType, patch)); err != nil {
		t.Fatalf("scale controller: %v", err)
	}
	if replicas > 0 {
		if err := e.waitControllerReady(ctx); err != nil {
			t.Fatalf("controller rollout: %v", err)
		}
		return
	}
	selector, err := metav1.LabelSelectorAsMap(d.Spec.Selector)
	if err != nil {
		t.Fatal(err)
	}
	e.Eventually(t, 180*time.Second, "controller Pods gone", func(ctx context.Context) (bool, error) {
		var pods corev1.PodList
		err := e.Client.List(ctx, &pods, client.InNamespace(framework.SystemNamespace), client.MatchingLabels(selector))
		return err == nil && len(pods.Items) == 0, err
	})
}

// Node returns a schedulable node name for selected-node annotations.
func (e *Env) Node(t *testing.T) string {
	t.Helper()
	var nodes corev1.NodeList
	if err := e.Client.List(t.Context(), &nodes); err != nil || len(nodes.Items) == 0 {
		t.Fatalf("list nodes: %v", err)
	}
	return nodes.Items[0].Name
}

// Eventually polls cond every two seconds until it succeeds, errors or times out.
func (e *Env) Eventually(t *testing.T, timeout time.Duration, what string, cond func(context.Context) (bool, error)) {
	t.Helper()
	if err := wait.PollUntilContextTimeout(t.Context(), 2*time.Second, timeout, true, cond); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

// Record returns the single trusted request-state record for a request, if present.
func (e *Env) Record(t *testing.T, ctx context.Context, uid string) (state.Record, bool, error) {
	t.Helper()
	var cms corev1.ConfigMapList
	if err := e.Client.List(ctx, &cms, client.InNamespace(framework.SystemNamespace), client.MatchingLabels{
		state.Prefix + "request-uid": uid, state.Prefix + "component": "request-state",
	}); err != nil {
		return state.Record{}, false, err
	}
	switch len(cms.Items) {
	case 0:
		return state.Record{}, false, nil
	case 1:
		r, err := state.Decode([]byte(cms.Items[0].Data["request.json"]))
		return r, err == nil, err
	default:
		t.Fatalf("request %s has %d request-state records", uid, len(cms.Items))
		return state.Record{}, false, nil
	}
}

// WaitRecord waits until the request record satisfies pred and returns it.
func (e *Env) WaitRecord(t *testing.T, uid string, timeout time.Duration, what string, pred func(state.Record) (bool, error)) state.Record {
	t.Helper()
	var last state.Record
	err := wait.PollUntilContextTimeout(t.Context(), 2*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		r, ok, err := e.Record(t, ctx, uid)
		if err != nil || !ok {
			return false, err
		}
		last = r
		return pred(r)
	})
	if err != nil {
		t.Fatalf("request %s %s (last phase=%s stage=%s reason=%s): %v", uid, what, last.Phase, last.Stage, last.Reason, err)
	}
	return last
}

// CurrentRecord returns the request record that must exist now.
func (e *Env) CurrentRecord(t *testing.T, uid string) state.Record {
	t.Helper()
	r, ok, err := e.Record(t, t.Context(), uid)
	if err != nil || !ok {
		t.Fatalf("request %s record: present=%v err=%v", uid, ok, err)
	}
	return r
}

// CleanupComplete reports whether worker-owned resources are gone or never existed.
func CleanupComplete(r state.Record) bool {
	done := func(s string) bool { return s == "complete" || s == "not-created" }
	return done(r.Cleanup.Worker) && done(r.Cleanup.Scratch) && done(r.Cleanup.Credentials)
}

// DeleteExact deletes obj only if its UID and resourceVersion are unchanged.
func (e *Env) DeleteExact(t *testing.T, obj client.Object) {
	t.Helper()
	uid, rv := obj.GetUID(), obj.GetResourceVersion()
	if err := e.Client.Delete(t.Context(), obj, client.Preconditions{UID: &uid, ResourceVersion: &rv}); err != nil {
		t.Fatalf("exact delete %T %s: %v", obj, obj.GetName(), err)
	}
}

// ConditionalDelete retries an exact delete through conflicts and this test's
// withdrawn admission fault, but never deletes a same-name replacement.
func (e *Env) ConditionalDelete(t *testing.T, obj client.Object, faultMessage string) {
	t.Helper()
	original := obj.GetUID()
	for range 30 {
		err := e.Client.Get(t.Context(), client.ObjectKeyFromObject(obj), obj)
		if client.IgnoreNotFound(err) != nil {
			t.Fatalf("conditional delete read: %v", err)
		}
		if err != nil {
			return
		}
		if obj.GetUID() != original {
			t.Fatalf("%v: %s", framework.ErrIdentityChanged, obj.GetName())
		}
		uid, rv := obj.GetUID(), obj.GetResourceVersion()
		done, retry, category, err := framework.DeleteOutcome(e.Client.Delete(t.Context(), obj, client.Preconditions{UID: &uid, ResourceVersion: &rv}), faultMessage)
		if done {
			return
		}
		if !retry {
			t.Fatalf("conditional delete %s (%s): %v", obj.GetName(), category, err)
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("conditional delete %s: retry limit reached", obj.GetName())
}

// Readback runs a fresh reader Pod that verifies every persisted fixture byte, then removes it.
func (e *Env) Readback(t *testing.T, claim string) {
	t.Helper()
	id := runID(t)
	reader := readerPod(claim+"-readback-"+id[:6], claim, e.WorkerImage)
	create(t, reader)
	e.WaitPodSucceeded(t, reader.Namespace, reader.Name)
	if err := e.Client.Get(t.Context(), client.ObjectKeyFromObject(reader), reader); err != nil {
		t.Fatal(err)
	}
	e.DeleteExact(t, reader)
	e.WaitGone(t, reader, 60*time.Second)
}

// Secrets lists every Secret in the fixture namespaces.
func (e *Env) Secrets(t *testing.T, ctx context.Context) []corev1.Secret {
	t.Helper()
	var all []corev1.Secret
	for _, ns := range []string{framework.SystemNamespace, framework.TenantNamespace} {
		var list corev1.SecretList
		if err := e.Client.List(ctx, &list, client.InNamespace(ns)); err != nil {
			t.Fatalf("list secrets: %v", err)
		}
		all = append(all, list.Items...)
	}
	return all
}

// ProtectSecretsDuring fails the test if any pre-existing protected Secret changes.
func (e *Env) ProtectSecretsDuring(t *testing.T) {
	t.Helper()
	snapshot := framework.ProtectSecrets(e.Secrets(t, t.Context()), framework.Release)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if changes := framework.SecretChanges(snapshot, e.Secrets(t, ctx)); len(changes) > 0 {
			t.Errorf("protected Secrets changed: %v", changes)
		}
	})
}

// selectedNodeClaim skips WaitForFirstConsumer so requests run without a consumer Pod.
func selectedNodeClaim(name, source, node string, annotations map[string]string) *corev1.PersistentVolumeClaim {
	a := map[string]string{"volume.kubernetes.io/selected-node": node}
	for k, v := range annotations {
		a[k] = v
	}
	return populatedClaim(name, source, a)
}

func errorf(format string, args ...any) error { return fmt.Errorf(format, args...) }

func jsonPatch(ops []map[string]any) ([]byte, error) { return json.Marshal(ops) }
