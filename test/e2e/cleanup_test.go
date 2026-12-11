//go:build e2e

package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

const faultMessage = "isolated cleanup test delete failure"

// denyWorkerDeletion installs an admission fault that denies DELETE only for
// controller-namespace Pods annotated with this test's request name. It returns
// the release function; the fault is also released at test end.
func denyWorkerDeletion(t *testing.T, name, requestName string) func() {
	t.Helper()
	annotation := strconv.Quote(state.Prefix + "request-name")
	policy := &admissionregistrationv1.ValidatingAdmissionPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: admissionregistrationv1.ValidatingAdmissionPolicySpec{
			FailurePolicy: ptr.To(admissionregistrationv1.Fail),
			MatchConstraints: &admissionregistrationv1.MatchResources{ResourceRules: []admissionregistrationv1.NamedRuleWithOperations{{
				RuleWithOperations: admissionregistrationv1.RuleWithOperations{
					Operations: []admissionregistrationv1.OperationType{admissionregistrationv1.Delete},
					Rule:       admissionregistrationv1.Rule{APIGroups: []string{""}, APIVersions: []string{"v1"}, Resources: []string{"pods"}},
				},
			}}},
			MatchConditions: []admissionregistrationv1.MatchCondition{{
				Name: "exact-test-request",
				Expression: "request.namespace == " + strconv.Quote(framework.SystemNamespace) +
					" && has(oldObject.metadata.annotations) && " + annotation + " in oldObject.metadata.annotations" +
					" && oldObject.metadata.annotations[" + annotation + "] == " + strconv.Quote(requestName),
			}},
			Validations: []admissionregistrationv1.Validation{{Expression: "false", Message: faultMessage}},
		},
	}
	binding := &admissionregistrationv1.ValidatingAdmissionPolicyBinding{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       admissionregistrationv1.ValidatingAdmissionPolicyBindingSpec{PolicyName: name, ValidationActions: []admissionregistrationv1.ValidationAction{admissionregistrationv1.Deny}},
	}
	create(t, policy, binding)
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		for _, o := range []client.Object{binding, policy} {
			if err := env.Client.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
				t.Errorf("release admission fault %s: %v", name, err)
			}
		}
	}
	t.Cleanup(release)
	// Let admission watches converge before the selected request exists.
	time.Sleep(3 * time.Second)
	return release
}

func request(t *testing.T, id, name, image string) (*corev1.PersistentVolumeClaim, string) {
	t.Helper()
	source := bootcImage(name, image)
	claim := selectedNodeClaim(name, source.Name, env.Node(t), nil)
	create(t, source, claim)
	env.Track(t, id, source, claim)
	return claim, string(claim.UID)
}

func getPod(t *testing.T, name string) *corev1.Pod {
	t.Helper()
	var p corev1.Pod
	if err := env.Client.Get(t.Context(), client.ObjectKey{Namespace: framework.SystemNamespace, Name: name}, &p); err != nil {
		t.Fatalf("pod %s: %v", name, err)
	}
	return &p
}

// Verified output survives repeated writer-delete denial and restarts.
func TestVerifiedOutputSurvivesDeleteDenialAndRestart(t *testing.T) {
	env.ProtectSecretsDuring(t)
	id := runID(t)
	name := "cleanup-" + id + "-verified"
	release := denyWorkerDeletion(t, "cleanup-"+id+"-deny", name)
	claim, uid := request(t, id, name, env.AllowedImage)

	verified := env.WaitRecord(t, uid, env.Config.PhaseWait, "verified result", func(r state.Record) (bool, error) {
		return r.Result != nil && r.Result.Verified, nil
	})
	writer := getPod(t, verified.Attempt.Worker.Name)
	err := env.Client.Delete(t.Context(), writer)
	if err == nil || !strings.Contains(err.Error(), faultMessage) {
		t.Fatalf("admission fault not effective: %v", err)
	}
	env.RestartController(t)
	current := env.WaitRecord(t, uid, env.Config.PhaseWait, "result preserved across restart", func(r state.Record) (bool, error) {
		return reflect.DeepEqual(r.Result, verified.Result), nil
	})
	if current.Attempt.Sequence != verified.Attempt.Sequence {
		t.Fatalf("restart started attempt %d", current.Attempt.Sequence)
	}
	release()
	completed := env.WaitRecord(t, uid, env.Config.PhaseWait, "succeeded with cleanup complete", func(r state.Record) (bool, error) {
		return r.Phase == "succeeded" && CleanupComplete(r), nil
	})
	if !reflect.DeepEqual(completed.Result, verified.Result) {
		t.Fatalf("result changed: %+v -> %+v", verified.Result, completed.Result)
	}
	env.Readback(t, claim.Name)
	env.RestartController(t)
	env.Readback(t, claim.Name)
}

// buildHoldImage wraps the fixture worker in an entrypoint that waits for
// SIGTERM for longer than any observation window, so abandonment must stop it.
func buildHoldImage(t *testing.T, id string) string {
	t.Helper()
	dir := t.TempDir()
	main := `package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM, syscall.SIGINT)
	select {
	case <-c:
		os.Exit(143)
	case <-time.After(3600 * time.Second):
	}
	if syscall.Exec("/fixture-worker", append([]string{"/fixture-worker"}, os.Args[1:]...), os.Environ()) != nil {
		os.Exit(1)
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module hold\n\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(dir string, name string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", name, args[0], err, out)
		}
		return out
	}
	run(dir, "go", "build", "-trimpath", "-o", "hold", ".")
	dockerfile := "FROM " + env.WorkerImage + "\nCOPY --chmod=0555 hold /hold\nENTRYPOINT [\"/hold\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "Containerfile"), []byte(dockerfile), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := os.Getenv("BOOTC_CONTAINER_TOOL")
	if tool == "" {
		tool = "podman"
	}
	tag := "localhost:5001/cleanup-fixture:" + id
	switch tool {
	case "podman":
		run(dir, tool, "build", "--tls-verify=false", "-f", "Containerfile", "-t", tag, ".")
		run(dir, tool, "push", "--tls-verify=false", tag)
	case "docker":
		run(dir, tool, "build", "-f", "Containerfile", "-t", tag, ".")
		run(dir, tool, "push", tag)
	default:
		t.Fatalf("unsupported container tool %q", tool)
	}
	repo, reference, err := fixtureImageRef(tag)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := registryManifestDigest(t.Context(), "http://127.0.0.1:5001", repo, reference)
	if err != nil {
		t.Fatal(err)
	}
	return "localhost:5001/" + repo + "@" + digest
}

// Deleting the source does not cancel admitted work; abandoning the claim
// stops the running writer across a restart without producing a result.
func TestAbandonedRunningWriterIsStopped(t *testing.T) {
	env.RestoreFixtureAtEnd(t)
	env.ProtectSecretsDuring(t)
	id := runID(t)
	env.DeployValues(t, env.Override(t, map[string]any{"worker.image": buildHoldImage(t, id)}))
	name := "cleanup-" + id + "-running"
	source := bootcImage(name, env.AllowedImage)
	claim := selectedNodeClaim(name, source.Name, env.Node(t), nil)
	create(t, source, claim)
	env.Track(t, id)
	uid := string(claim.UID)

	live := env.WaitRecord(t, uid, env.Config.PhaseWait, "writer admitted", func(r state.Record) (bool, error) {
		return r.Attempt != nil && r.Attempt.Worker != nil, nil
	})
	env.Eventually(t, env.Config.PhaseWait, "writer running", func(ctx context.Context) (bool, error) {
		var p corev1.Pod
		err := env.Client.Get(ctx, client.ObjectKey{Namespace: framework.SystemNamespace, Name: live.Attempt.Worker.Name}, &p)
		return err == nil && p.Status.Phase == corev1.PodRunning, client.IgnoreNotFound(err)
	})
	if err := env.Client.Get(t.Context(), client.ObjectKeyFromObject(source), source); err != nil {
		t.Fatal(err)
	}
	env.DeleteExact(t, source)
	time.Sleep(8 * time.Second)
	if still := env.CurrentRecord(t, uid); !reflect.DeepEqual(still.Attempt.Worker, live.Attempt.Worker) || still.Attempt.StopRequestedAt != "" {
		t.Fatalf("source deletion cancelled admitted work: %+v", still.Attempt)
	}
	if err := env.Client.Get(t.Context(), client.ObjectKeyFromObject(claim), claim); err != nil {
		t.Fatal(err)
	}
	env.DeleteExact(t, claim)
	env.RestartController(t)
	stopped := env.WaitRecord(t, uid, env.Config.PhaseWait, "abandoned writer stopped", func(r state.Record) (bool, error) {
		return CleanupComplete(r), nil
	})
	if stopped.Attempt.StopRequestedAt == "" || stopped.Attempt.WritersStoppedAt == "" || stopped.Attempt.Sequence != live.Attempt.Sequence || stopped.Result != nil {
		t.Fatalf("abandonment attempt=%+v result=%+v", stopped.Attempt, stopped.Result)
	}
	releaseBySource(t, name, claim)
}

// releaseBySource lets a deleting claim whose source is gone finalize: the
// library looks the datasource up while releasing its finalizer.
func releaseBySource(t *testing.T, name string, claim *corev1.PersistentVolumeClaim) {
	t.Helper()
	if t.Failed() {
		return
	}
	source := bootcImage(name, env.AllowedImage)
	create(t, source)
	env.WaitGone(t, claim, 120*time.Second)
	if err := env.Client.Delete(t.Context(), source); client.IgnoreNotFound(err) != nil {
		t.Fatal(err)
	}
}

// A same-name replacement of a stale writer is never deleted by cleanup; the
// controller reports the identity mismatch and preserves scratch evidence.
func TestStaleWriterIdentityIsNeverDeleted(t *testing.T) {
	env.ProtectSecretsDuring(t)
	id := runID(t)
	name := "cleanup-" + id + "-stale"
	release := denyWorkerDeletion(t, "cleanup-"+id+"-stale", name)
	_, uid := request(t, id, name, env.AllowedImage)

	stale := env.WaitRecord(t, uid, env.Config.PhaseWait, "result with stopped writer", func(r state.Record) (bool, error) {
		return r.Result != nil && r.Attempt.WritersStoppedAt != "", nil
	})
	env.Eventually(t, env.Config.PhaseWait, "writer retention finalizer released", func(ctx context.Context) (bool, error) {
		var p corev1.Pod
		if err := env.Client.Get(ctx, client.ObjectKey{Namespace: framework.SystemNamespace, Name: stale.Attempt.Worker.Name}, &p); err != nil {
			return false, err
		}
		for _, f := range p.Finalizers {
			if f == state.Prefix+"retain-writer" {
				return false, nil
			}
		}
		return true, nil
	})

	var foreign *corev1.Pod
	func() {
		env.ScaleController(t, 0)
		defer env.ScaleController(t, 1)
		release()
		old := getPod(t, stale.Attempt.Worker.Name)
		env.ConditionalDelete(t, old.DeepCopy(), faultMessage)
		env.Eventually(t, env.Config.PhaseWait, "stale writer removed", func(ctx context.Context) (bool, error) {
			var p corev1.Pod
			err := env.Client.Get(ctx, client.ObjectKeyFromObject(old), &p)
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			return err == nil && p.UID != old.UID, client.IgnoreNotFound(err)
		})
		foreign = harmlessReplacement(old)
		create(t, foreign)
	}()

	diagnosed := env.WaitRecord(t, uid, env.Config.PhaseWait, "identity mismatch reported", func(r state.Record) (bool, error) {
		d := r.CleanupDiagnostic
		return d != nil && d.Reason == "ResourceIdentityMismatch" && d.Resource != nil && d.Resource.UID == string(foreign.UID), nil
	})
	if !reflect.DeepEqual(diagnosed.Result, stale.Result) || diagnosed.Cleanup.Scratch == "complete" {
		t.Fatalf("mismatch changed result or completed scratch: %+v %s", diagnosed.Result, diagnosed.Cleanup.Scratch)
	}
	var scratch corev1.PersistentVolumeClaim
	if err := env.Client.Get(t.Context(), client.ObjectKey{Namespace: framework.SystemNamespace, Name: stale.Attempt.Scratch.Name}, &scratch); err != nil || string(scratch.UID) != stale.Attempt.Scratch.UID {
		t.Fatalf("scratch evidence not preserved: %v", err)
	}
	if got := getPod(t, foreign.Name); got.UID != foreign.UID {
		t.Fatal("foreign replacement was replaced")
	}
	var terminal corev1.Pod
	env.Eventually(t, env.Config.PhaseWait, "replacement terminates", func(ctx context.Context) (bool, error) {
		err := env.Client.Get(ctx, client.ObjectKeyFromObject(foreign), &terminal)
		return err == nil && (terminal.Status.Phase == corev1.PodSucceeded || terminal.Status.Phase == corev1.PodFailed), err
	})
	if terminal.Status.Phase != corev1.PodFailed {
		t.Fatal("absent-path verifier must fail harmlessly")
	}
	env.DeleteExact(t, &terminal)
	env.WaitRecord(t, uid, env.Config.PhaseWait, "succeeded with cleanup complete", func(r state.Record) (bool, error) {
		return r.Phase == "succeeded" && CleanupComplete(r), nil
	})
}

// harmlessReplacement is a same-name verifier with no storage that fails on an absent path.
func harmlessReplacement(old *corev1.Pod) *corev1.Pod {
	c := old.Spec.Containers[0]
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: old.Name, Namespace: old.Namespace},
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			AutomountServiceAccountToken: ptr.To(false),
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: ptr.To(true), RunAsUser: ptr.To[int64](65532), RunAsGroup: ptr.To[int64](65532),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{{
				Name: "verify", Image: c.Image, Command: []string{"/fixture-worker"},
				Args:      []string{"--verify-only", "--output", "/bootc-cleanup-intentionally-absent/disk.raw"},
				Resources: *c.Resources.DeepCopy(),
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: ptr.To(false), ReadOnlyRootFilesystem: ptr.To(true),
					Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
			}},
		},
	}
}

// Deleting a failed request's source blocks the library's normal cleanup; the
// observer reports the retained obligation and the documented operator
// procedure retires the request without leaving PV objects.
func TestFailedRequestOperatorRecovery(t *testing.T) {
	env.ProtectSecretsDuring(t)
	id := runID(t)
	name := "cleanup-" + id + "-failed"
	source := bootcImage(name, "registry.invalid/unsupported:v1")
	claim := selectedNodeClaim(name, source.Name, env.Node(t), nil)
	create(t, source, claim)
	env.Track(t, id)
	uid := string(claim.UID)
	env.WaitRecord(t, uid, env.Config.PhaseWait, "failed with cleanup complete", func(r state.Record) (bool, error) {
		return r.Phase == "failed" && CleanupComplete(r), nil
	})
	for _, o := range []client.Object{source, claim} {
		if err := env.Client.Get(t.Context(), client.ObjectKeyFromObject(o), o); err != nil {
			t.Fatal(err)
		}
		env.DeleteExact(t, o)
	}
	retained := env.WaitRecord(t, uid, env.Config.PhaseWait, "retained library obligation", func(r state.Record) (bool, error) {
		d := r.CleanupDiagnostic
		return d != nil && (d.Reason == "LibraryPrimeRetained" || d.Reason == "LibraryFinalizerRetained"), nil
	})
	var prime corev1.PersistentVolumeClaim
	if err := env.Client.Get(t.Context(), client.ObjectKey{Namespace: framework.SystemNamespace, Name: retained.Prime.Name}, &prime); err != nil {
		t.Fatal(err)
	}
	if string(prime.UID) != retained.Prime.UID || retained.Result != nil || !CleanupComplete(retained) {
		t.Fatalf("retained prime %s/%s result=%+v", prime.UID, retained.Prime.UID, retained.Result)
	}
	primeUID := prime.UID
	env.DeleteExact(t, &prime)
	env.WaitGone(t, &prime, 120*time.Second)
	releaseClaimFinalizer(t, claim)
	env.Eventually(t, env.Config.PhaseWait, "request record retired", func(ctx context.Context) (bool, error) {
		_, ok, err := env.Record(t, ctx, uid)
		return !ok, err
	})
	var pvs corev1.PersistentVolumeList
	if err := env.Client.List(t.Context(), &pvs); err != nil {
		t.Fatal(err)
	}
	for _, pv := range pvs.Items {
		if ref := pv.Spec.ClaimRef; ref != nil && (ref.UID == claim.UID || ref.UID == primeUID) {
			t.Errorf("request retired while PV %s remains linked", pv.Name)
		}
	}
}

// releaseClaimFinalizer removes only the library's protection finalizer from a
// deleting claim, guarded by UID and resourceVersion JSON-patch tests.
func releaseClaimFinalizer(t *testing.T, claim *corev1.PersistentVolumeClaim) {
	t.Helper()
	env.Eventually(t, 60*time.Second, "release original claim", func(ctx context.Context) (bool, error) {
		var c corev1.PersistentVolumeClaim
		if err := env.Client.Get(ctx, client.ObjectKeyFromObject(claim), &c); err != nil {
			return apierrors.IsNotFound(err), client.IgnoreNotFound(err)
		}
		if c.UID != claim.UID || c.DeletionTimestamp == nil {
			return false, errorf("claim %s identity changed or not deleting", c.Name)
		}
		keep := []string{}
		for _, f := range c.Finalizers {
			if f != state.Prefix+"populate-target-protection" {
				keep = append(keep, f)
			}
		}
		patch, err := jsonPatch([]map[string]any{
			{"op": "test", "path": "/metadata/uid", "value": string(c.UID)},
			{"op": "test", "path": "/metadata/resourceVersion", "value": c.ResourceVersion},
			{"op": "replace", "path": "/metadata/finalizers", "value": keep},
		})
		if err != nil {
			return false, err
		}
		// A failed test operation (Invalid) means the claim changed; re-read and retry.
		if err := env.Client.Patch(ctx, &c, client.RawPatch(types.JSONPatchType, patch)); err != nil && !apierrors.IsInvalid(err) && !apierrors.IsConflict(err) && !apierrors.IsNotFound(err) {
			return false, err
		}
		return false, nil
	})
}
