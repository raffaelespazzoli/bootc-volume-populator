package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
	"k8s.io/client-go/util/workqueue"
	"sigs.k8s.io/controller-runtime/pkg/client"
	crfake "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/priorityqueue"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// Legacy scenario adapter: production has no whole-store polling loop.
func (p *Provider) observeOnce(ctx context.Context) {
	records, err := p.Client.CoreV1().ConfigMaps(p.Store.Namespace).List(ctx, metav1.ListOptions{LabelSelector: state.Prefix + "installation-id=" + p.Store.InstallationID + "," + state.Prefix + "component=request-state"})
	if err != nil {
		return
	}
	for _, candidate := range records.Items {
		_, _ = p.reconcileRequest(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Namespace: candidate.Namespace, Name: candidate.Name}})
	}
}

func TestRelatedResourceMapping(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	cm, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	r.Prime.PV = &state.PVIdentity{Name: "pv", UID: "pv-uid"}
	r.Retry = &state.Retry{Version: 1, ResetImage: "registry.test/reset@sha256:" + strings.Repeat("a", 64), ServiceAccount: "worker"}
	data, _ := json.Marshal(r)
	cm.Data["request.json"] = string(data)
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	reader := crfake.NewClientBuilder().WithScheme(scheme).WithObjects(cm).WithIndex(&corev1.ConfigMap{}, relatedResourceIndex, p.relatedResources).Build()
	mapper := p.mapResource(reader)
	expected := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: cm.Namespace, Name: cm.Name}}
	for _, obj := range []client.Object{params.Pvc, params.PvcPrime, pod, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: p.Store.Namespace, Name: state.Name("reset", p.Store.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)}}, &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pv"}}, &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "control", Name: r.Attempt.Scratch.Name}}} {
		actual := mapper(context.Background(), obj)
		if len(actual) != 1 || actual[0] != expected {
			t.Fatalf("mapping %T %s: %v", obj, obj.GetName(), actual)
		}
	}
	// A replacement at the same name still routes to the old record; live UID
	// validation, rather than an event's metadata, decides whether it can mutate.
	replacement := params.Pvc.DeepCopy()
	replacement.UID = "replacement"
	if got := mapper(context.Background(), replacement); len(got) != 1 {
		t.Fatal(got)
	}
	if got := mapper(context.Background(), &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "other", Name: params.Pvc.Name}}); len(got) != 0 {
		t.Fatal(got)
	}
	// Update/delete handling must enqueue both sides of an index relationship change.
	q := workqueue.NewTypedRateLimitingQueue(workqueue.DefaultTypedControllerRateLimiter[reconcile.Request]())
	defer q.ShutDown()
	h := handler.EnqueueRequestsFromMapFunc(mapper)
	h.Update(context.Background(), event.UpdateEvent{ObjectOld: params.Pvc, ObjectNew: &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "other", Name: "claim"}}}, q)
	if q.Len() != 1 {
		t.Fatal("update dropped old mapping")
	}
	key, _ := q.Get()
	q.Done(key)
	q.Forget(key)
	h.Delete(context.Background(), event.DeleteEvent{Object: params.Pvc}, q)
	if q.Len() != 1 {
		t.Fatal("delete dropped mapping")
	}
	// Corrupt JSON still indexes the diagnostic target using protected metadata.
	cm.Annotations = map[string]string{state.Prefix + "request-namespace": params.Pvc.Namespace, state.Prefix + "request-name": params.Pvc.Name}
	cm.Data["request.json"] = "corrupt"
	if err := reader.Update(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	if got := mapper(context.Background(), params.Pvc); len(got) != 1 {
		t.Fatal("corrupt record lost diagnostic mapping", got)
	}
	if got := mapper(context.Background(), pod); len(got) != 0 {
		t.Fatal("stale index survived record update", got)
	}
}

func TestReconcileReadFailureRetriesWithoutDurableFailure(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	before, _, _ := p.Store.Load(context.Background(), identity(params.Pvc))
	fail := true
	p.Client.(*fake.Clientset).PrependReactor("get", "persistentvolumeclaims", func(a ktesting.Action) (bool, runtime.Object, error) {
		if fail {
			return true, nil, errors.New("temporary API error")
		}
		return false, nil, nil
	})
	key := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: before.Namespace, Name: before.Name}}
	if _, err := p.reconcileRequest(context.Background(), key); err == nil {
		t.Fatal("transient failure did not request retry")
	}
	after, _, _ := p.Store.Load(context.Background(), identity(params.Pvc))
	if after.Data["request.json"] != before.Data["request.json"] {
		t.Fatal("read error changed durable state")
	}
	fail = false
	if _, err := p.reconcileRequest(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	claim, _ := p.Client.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Get(context.Background(), params.Pvc.Name, metav1.GetOptions{})
	if claim.Annotations[state.Prefix+"phase"] == "succeeded" {
		t.Fatal("recovery did not repair forged success")
	}
}

func TestRetainedRequestsDoNotBlockUnrelatedCallbacks(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	// Simulate another observer blocked on an API read while holding its request
	// lock. Neither a new request's callback nor its observer may wait for it.
	release := p.locks.lock("retained-record")
	defer release()
	for i := 0; i < 1000; i++ {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "control", Name: fmt.Sprintf("retained-%d", i)}}
		if _, err := p.Client.CoreV1().ConfigMaps("control").Create(context.Background(), cm, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	p.Client.(*fake.Clientset).ClearActions()
	done := make(chan error, 1)
	go func() { _, err := p.Complete(context.Background(), params); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("unrelated callback blocked by retained request")
	}
	key := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: "control", Name: state.Name("request", installation, params.Pvc.Namespace, string(params.Pvc.UID), 0)}}
	if _, err := p.reconcileRequest(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	for _, action := range p.Client.(*fake.Clientset).Actions() {
		if action.GetVerb() == "list" {
			t.Fatalf("request reconciliation scanned resources: %v", action)
		}
	}
}

func TestRequestLocksSerializeAndRelease(t *testing.T) {
	var locks requestLocks
	var active, maximum atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := locks.lock("same")
			count := active.Add(1)
			if count > maximum.Load() {
				maximum.Store(count)
			}
			goruntime.Gosched()
			active.Add(-1)
			unlock()
		}()
	}
	wg.Wait()
	if maximum.Load() != 1 || len(locks.entries) != 0 {
		t.Fatalf("maximum=%d entries=%d", maximum.Load(), len(locks.entries))
	}
}

func TestProjectionFailureDoesNotBlockTerminalCleanup(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	terminate(t, p, pod, success, 0)
	ctx := context.Background()
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	r.Fail("WorkerInterrupted")
	if _, err = p.Store.Save(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	p.Client.(*fake.Clientset).PrependReactor("update", "persistentvolumeclaims", func(a ktesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == params.Pvc.Namespace {
			return true, nil, errors.New("status update denied")
		}
		return false, nil, nil
	})
	key := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: cm.Namespace, Name: cm.Name}}
	if _, err = p.reconcileRequest(ctx, key); err == nil {
		t.Fatal("projection failure did not retain retry obligation")
	}
	if _, err = p.Client.CoreV1().Pods(pod.Namespace).Get(ctx, pod.Name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatalf("status failure blocked owned worker deletion: %v", err)
	}
	if _, err = p.reconcileRequest(ctx, key); err == nil {
		t.Fatal("projection failure did not continue retrying")
	}
	_, r, err = p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	if r.Cleanup.Worker != "complete" || r.Cleanup.Scratch != "complete" {
		t.Fatalf("cleanup did not converge independently: %+v", r.Cleanup)
	}
}

// The initial-list record has no live event (for example, its replacement Pod
// lacks installation labels). Continued unrelated events must not starve it.
func TestObserverInitialListFairness(t *testing.T) {
	opts := observerControllerOptions()
	if opts.UsePriorityQueue == nil || *opts.UsePriorityQueue {
		t.Fatal("observer must explicitly select FIFO for restart discoveries")
	}
	for _, usePriority := range []bool{false, true} {
		name := "production-fifo"
		if usePriority {
			name = "previous-priority-default"
		}
		t.Run(name, func(t *testing.T) {
			var q workqueue.TypedRateLimitingInterface[reconcile.Request]
			if usePriority {
				q = priorityqueue.New[reconcile.Request]("")
			} else {
				q = workqueue.NewTypedRateLimitingQueue(opts.RateLimiter)
			}
			defer q.ShutDown()
			h := &handler.EnqueueRequestForObject{}
			retained := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "control", Name: "retained"}}
			h.Create(context.Background(), event.CreateEvent{Object: retained, IsInInitialList: true}, q)
			seen := false
			for i := 0; i < 32; i++ {
				live := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "control", Name: fmt.Sprintf("live-%d", i)}}
				h.Create(context.Background(), event.CreateEvent{Object: live}, q)
				key, shutdown := q.Get()
				if shutdown {
					t.Fatal("queue unexpectedly shut down")
				}
				q.Done(key)
				if key.Name == retained.Name {
					seen = true
					if i != 0 {
						t.Fatal("FIFO retained record was overtaken by newer events")
					}
				}
			}
			if seen == usePriority {
				t.Fatalf("retained record processed=%v, priority queue=%v", seen, usePriority)
			}
			if usePriority {
				// It remained pending throughout the live stream, rather than
				// being dropped. With no new live event it is finally served.
				key, _ := q.Get()
				q.Done(key)
				if key.Name != retained.Name {
					t.Fatalf("pending retained record missing: %v", key)
				}
			}
		})
	}
}

func TestObservationIntervalsPreserveActiveRetryAndCorrectionPolling(t *testing.T) {
	for _, tc := range []struct {
		name       string
		retry      bool
		terminal   bool
		diagnostic string
		want       time.Duration
	}{
		{"scheduled retry", true, false, "", 5 * time.Second},
		{"active retry with retained prime", true, false, "LibraryPrimeRetained", 5 * time.Second},
		{"terminal correction", true, true, "", time.Minute},
		{"terminal correction with retained finalizer", true, true, "LibraryFinalizerRetained", time.Minute},
		{"pending cleanup overrides terminal", true, true, "CleanupPending", 5 * time.Second},
		{"manual finalizer recovery", false, true, "LibraryFinalizerRetained", 5 * time.Minute},
		{"manual identity recovery", false, true, "ResourceIdentityMismatch", 5 * time.Minute},
		{"settled", false, true, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := state.Record{}
			r.Cycle.Terminal = tc.terminal
			r.Cycle.AttemptsStarted = 2
			if tc.retry {
				r.Retry = &state.Retry{Version: 1}
				if !tc.terminal {
					r.Cycle.NextRetryAt = "2026-11-16T12:00:30Z"
				}
			}
			if tc.diagnostic != "" {
				r.CleanupDiagnostic = &state.CleanupDiagnostic{Version: 1, Reason: tc.diagnostic}
			}
			before := r.Cycle
			if got := observationInterval(r); got != tc.want {
				t.Fatalf("interval %s, want %s", got, tc.want)
			}
			if r.Cycle != before {
				t.Fatal("poll selection altered durable retry budget or deadline")
			}
		})
	}
}

func TestManualCleanupResourceEventBypassesSlowFallback(t *testing.T) {
	p, params, pod := fixtureProvider(t)
	ctx := context.Background()
	// Begin with provider-owned resources already cleaned; only the library
	// prime remains, as on a retained failed request after restart.
	if err := p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	r.Fail("WorkerInterrupted")
	r.Attempt.WritersStoppedAt = "2026-11-16T12:00:00Z"
	r.Cleanup.Worker = "complete"
	r.Cleanup.Scratch = "complete"
	if _, err = p.Store.Save(ctx, cm, r); err != nil {
		t.Fatal(err)
	}
	key := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: cm.Namespace, Name: cm.Name}}
	var result reconcile.Result
	for i := 0; i < 4; i++ {
		result, err = p.reconcileRequest(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if result.RequeueAfter == 5*time.Minute {
			break
		}
	}
	if result.RequeueAfter != 5*time.Minute {
		t.Fatalf("manual cleanup still polls quickly: %+v", result)
	}
	cm, r, err = p.Store.Load(ctx, identity(params.Pvc))
	if err != nil || r.CleanupDiagnostic == nil || r.CleanupDiagnostic.Reason != "LibraryPrimeRetained" {
		t.Fatalf("expected retained-prime diagnostic: %+v, %v", r.CleanupDiagnostic, err)
	}
	before := r.Cycle
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	reader := crfake.NewClientBuilder().WithScheme(scheme).WithObjects(cm).WithIndex(&corev1.ConfigMap{}, relatedResourceIndex, p.relatedResources).Build()
	q := workqueue.NewTypedRateLimitingQueue(observerControllerOptions().RateLimiter)
	defer q.ShutDown()
	q.AddAfter(key, result.RequeueAfter)
	// Simulate the library/operator completing its obligation. Its deletion
	// event must bypass the five-minute fallback and reconcile fresh API state.
	if err = p.Client.CoreV1().PersistentVolumeClaims(params.PvcPrime.Namespace).Delete(ctx, params.PvcPrime.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	h := handler.EnqueueRequestsFromMapFunc(p.mapResource(reader))
	h.Delete(ctx, event.DeleteEvent{Object: params.PvcPrime}, q)
	if q.Len() != 1 {
		t.Fatal("prime deletion did not enqueue immediate recovery")
	}
	actual, _ := q.Get()
	q.Done(actual)
	if actual != key {
		t.Fatal("event routed to a different request")
	}
	result, err = p.reconcileRequest(ctx, actual)
	if err != nil || result.RequeueAfter != 0 {
		t.Fatalf("recovery did not settle: %+v, %v", result, err)
	}
	_, r, err = p.Store.Load(ctx, identity(params.Pvc))
	if err != nil || r.CleanupDiagnostic != nil || r.Cleanup.Prime != "complete" || r.Cycle != before {
		t.Fatalf("recovery changed budget or retained diagnostic: %+v, %v", r, err)
	}
	if _, err = p.Client.CoreV1().PersistentVolumes().Get(ctx, "pv", metav1.GetOptions{}); err != nil {
		t.Fatalf("observer removed library-owned volume: %v", err)
	}
}
