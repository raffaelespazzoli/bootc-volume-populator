package provider

import (
	"context"
	"errors"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/workqueue"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

const relatedResourceIndex = "bootc.related-resource"

// NewObserver builds the independent request observer. Start it only under the
// existing installation Lease: this manager does not elect another leader or
// participate in library prime provisioning, population, or PV handoff.
func (p *Provider) NewObserver(ctx context.Context, config *rest.Config) (manager.Manager, error) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, err
	}
	noResync := time.Duration(0)
	mgr, err := ctrl.NewManager(config, ctrl.Options{
		Scheme: scheme, LeaderElection: false,
		Metrics: metricsserver.Options{BindAddress: "0"}, HealthProbeBindAddress: "0",
		Cache: cache.Options{SyncPeriod: &noResync, ReaderFailOnMissingInformer: true, ByObject: map[client.Object]cache.ByObject{
			&corev1.ConfigMap{}: {Namespaces: map[string]cache.Config{p.Store.Namespace: {}}, Label: labels.SelectorFromSet(map[string]string{state.Prefix + "installation-id": p.Store.InstallationID, state.Prefix + "component": "request-state"})},
			&corev1.Pod{}:       {Namespaces: map[string]cache.Config{p.Store.Namespace: {}}, Label: labels.SelectorFromSet(map[string]string{state.Prefix + "installation-id": p.Store.InstallationID})},
		}},
	})
	if err != nil {
		return nil, err
	}
	if err = p.setupObserver(ctx, mgr); err != nil {
		return nil, err
	}
	return mgr, nil
}

func (p *Provider) setupObserver(ctx context.Context, mgr manager.Manager) error {
	if err := mgr.GetFieldIndexer().IndexField(ctx, &corev1.ConfigMap{}, relatedResourceIndex, p.relatedResources); err != nil {
		return err
	}
	mapper := handler.EnqueueRequestsFromMapFunc(p.mapResource(mgr.GetClient()))
	return ctrl.NewControllerManagedBy(mgr).
		Named("request-observer").
		For(&corev1.ConfigMap{}, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Watches(&corev1.PersistentVolumeClaim{}, mapper, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Watches(&corev1.PersistentVolume{}, mapper, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Watches(&corev1.Pod{}, mapper, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		WithOptions(observerControllerOptions()).
		Complete(reconcile.Func(p.reconcileRequest))
}

func observerControllerOptions() controller.Options {
	return controller.Options{
		// Restart discoveries must not starve behind live updates. The default
		// priority queue gives initial-list records lower priority without aging.
		UsePriorityQueue:        ptr.To(false),
		MaxConcurrentReconciles: 4,
		ReconciliationTimeout:   30 * time.Second,
		RateLimiter:             workqueue.NewTypedItemExponentialFailureRateLimiter[reconcile.Request](time.Second, 30*time.Second),
	}
}

func resourceKey(kind, namespace, name string) string { return kind + "/" + namespace + "/" + name }

// Index names (not UIDs) so deletion/recreation also wakes the old request.
// These hints route events only. All authorization uses fresh API reads below.
func (p *Provider) relatedResources(obj client.Object) []string {
	cm := obj.(*corev1.ConfigMap)
	keys := []string{}
	if diagnostic, err := p.Store.DiagnosticRequest(cm); err == nil {
		keys = append(keys, resourceKey("pvc", diagnostic.Namespace, diagnostic.Name))
	}
	r, err := state.Decode([]byte(cm.Data["request.json"]))
	if err != nil {
		return keys
	}
	keys = append(keys, resourceKey("pvc", r.Request.Namespace, r.Request.Name), resourceKey("pvc", r.Prime.Namespace, r.Prime.Name))
	if r.Result != nil {
		keys = append(keys, resourceKey("pv", "", r.Result.PV.Name))
	}
	if r.Prime.PV != nil {
		keys = append(keys, resourceKey("pv", "", r.Prime.PV.Name))
	}
	if r.Attempt != nil {
		if r.Retry != nil {
			keys = append(keys, resourceKey("pod", p.Store.Namespace, state.Name("reset", p.Store.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)))
		}
		// Deterministic names also cover create-response/record-write crash windows.
		keys = append(keys, resourceKey("pod", p.Store.Namespace, state.Name("worker", p.Store.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)), resourceKey("pvc", p.Store.Namespace, state.Name("scratch", p.Store.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)))
	}
	return keys
}

func (p *Provider) mapResource(reader client.Reader) handler.MapFunc {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		kind := ""
		switch obj.(type) {
		case *corev1.PersistentVolumeClaim:
			kind = "pvc"
		case *corev1.PersistentVolume:
			kind = "pv"
		case *corev1.Pod:
			kind = "pod"
		default:
			return nil
		}
		var records corev1.ConfigMapList
		// This is an indexed local cache lookup, never a live whole-store API scan.
		if err := reader.List(ctx, &records, client.InNamespace(p.Store.Namespace), client.MatchingFields{relatedResourceIndex: resourceKey(kind, obj.GetNamespace(), obj.GetName())}); err != nil {
			ctrl.LoggerFrom(ctx).Error(err, "request event index lookup failed")
			return nil
		}
		requests := make([]reconcile.Request, 0, len(records.Items))
		for _, cm := range records.Items {
			requests = append(requests, reconcile.Request{NamespacedName: types.NamespacedName{Namespace: cm.Namespace, Name: cm.Name}})
		}
		return requests
	}
}

func (p *Provider) reconcileRequest(ctx context.Context, request reconcile.Request) (reconcile.Result, error) {
	if request.Namespace != p.Store.Namespace {
		return reconcile.Result{}, nil
	}
	defer p.locks.lock(request.Name)()
	err := p.observeRequest(ctx, request.Name)
	// Return only bounded safe errors to controller-runtime logs; failed reads
	// retry this key with backoff and never fabricate durable failure state.
	if err == nil {
		cm, e := p.Client.CoreV1().ConfigMaps(p.Store.Namespace).Get(ctx, request.Name, metav1.GetOptions{})
		if e == nil {
			r, e := state.Decode([]byte(cm.Data["request.json"]))
			if e == nil {
				return reconcile.Result{RequeueAfter: observationInterval(r)}, nil
			}
		}
	}
	return reconcile.Result{}, safe(err)
}

// observationInterval retains fast progress for active work without repeatedly
// spending the shared API budget on settled requests needing operator recovery.
// Indexed resource events still wake those requests immediately. Terminal retry
// records need a shorter fallback because credential corrections are not watched.
func observationInterval(r state.Record) time.Duration {
	if r.CleanupDiagnostic != nil && r.CleanupDiagnostic.Reason == "CleanupPending" {
		return 5 * time.Second
	}
	if r.Retry != nil && r.Result == nil {
		if !r.Cycle.Terminal {
			return 5 * time.Second
		}
		return time.Minute
	}
	if r.CleanupDiagnostic != nil {
		return 5 * time.Minute
	}
	return 0
}

func (p *Provider) observeRequest(ctx context.Context, name string) error {
	candidate, err := p.Client.CoreV1().ConfigMaps(p.Store.Namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return diag.Error(err, "observe request configmap read failed", "name", name)
	}
	decoded, err := state.Decode([]byte(candidate.Data["request.json"]))
	if err != nil || candidate.Name != state.Name("request", p.Store.InstallationID, decoded.Request.Namespace, decoded.Request.UID, 0) {
		return p.diagnoseRecord(ctx, candidate)
	}
	cm, r, err := p.Store.Load(ctx, decoded.Request)
	if err != nil {
		if errors.Is(err, state.ErrRecovery) {
			return p.diagnoseRecord(ctx, candidate)
		}
		return diag.Error(err, "observe request store load failed")
	}
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	missing := apierrors.IsNotFound(err) || err == nil && string(claim.UID) != r.Request.UID
	if err != nil && !apierrors.IsNotFound(err) {
		return diag.Error(err, "observe request original PVC read failed")
	}
	if missing || claim.DeletionTimestamp != nil {
		// Provider resources may be reclaimed; cleanup never deletes prime/PV/result.
		return p.reconcileCleanup(ctx, cm, r, true)
	}
	if r.Result != nil {
		pv, e := p.Client.CoreV1().PersistentVolumes().Get(ctx, r.Result.PV.Name, metav1.GetOptions{})
		if e != nil && !apierrors.IsNotFound(e) {
			return diag.Error(e, "observe request result PV read failed")
		}
		if e == nil && string(pv.UID) == r.Result.PV.UID && claim.Status.Phase == corev1.ClaimBound && claim.Spec.VolumeName == pv.Name && pv.Spec.ClaimRef != nil && string(pv.Spec.ClaimRef.UID) == r.Request.UID && pv.Spec.ClaimRef.Namespace == r.Request.Namespace && pv.Spec.ClaimRef.Name == r.Request.Name {
			r.Phase = "succeeded"
			r.Stage = "complete"
			r.Reason = "Succeeded"
			r.Cycle.Terminal = true
		}
		_, e = p.Client.CoreV1().PersistentVolumeClaims(r.Prime.Namespace).Get(ctx, r.Prime.Name, metav1.GetOptions{})
		if e != nil && !apierrors.IsNotFound(e) {
			return diag.Error(e, "observe request result PV read failed")
		}
		if apierrors.IsNotFound(e) {
			r.Cleanup.Prime = "complete"
		}
		found := false
		for _, f := range claim.Finalizers {
			if f == "bootc-volume-populator.redhat-cop.com/populate-target-protection" {
				found = true
			}
		}
		if !found {
			r.Cleanup.Finalizer = "complete"
		}
		cm, r, e = p.persist(ctx, cm, r)
		if e != nil {
			return diag.Error(e, "observe request succeeded-state persist failed")
		}
	}
	if r.Retry != nil && r.Result == nil && r.Attempt != nil && (r.Attempt.State == "failed" || r.Attempt.State == "reserved") {
		prime, e := p.Client.CoreV1().PersistentVolumeClaims(r.Prime.Namespace).Get(ctx, r.Prime.Name, metav1.GetOptions{})
		if e != nil {
			return safe(e)
		}
		params, e := p.liveParams(ctx, claim, prime)
		if e != nil {
			return e
		}
		e = p.populateLocked(ctx, params)
		// Even a nil return may have advanced into active work. Always reload
		// before deciding whether this attempt still requires failure cleanup.
		var loadErr error
		cm, r, loadErr = p.Store.Load(ctx, r.Request)
		if loadErr != nil {
			return diag.Error(loadErr, "observe request reload after populate failed")
		}

		if r.Result == nil && r.Attempt != nil && r.Attempt.State == "failed" {
			return p.reconcileCleanup(ctx, cm, r, false)
		}
		if e != nil && (e.Error() == "RetryScheduled" || e.Error() == "RetryExhausted" || e.Error() == r.Reason) {
			return p.project(ctx, r)
		}
		return diag.Error(e, "observe request populate failed")
	}
	if r.SchemaVersion != 1 {
		return providerRecovery("unsupported request record schema for observation")
	}
	if r.Attempt != nil && r.Attempt.State == "running" && r.Result == nil && r.Failure == nil {
		return p.observeActiveDiagnostic(ctx, cm, r)
	}
	projectionErr := p.project(ctx, r)
	if r.Phase == "failed" || r.Phase == "succeeded" {
		// Tenant status delivery cannot gate cleanup of trusted owned resources.
		// Retry either failure while retaining both independent obligations.
		return errors.Join(projectionErr, p.reconcileCleanup(ctx, cm, r, false))
	}
	return projectionErr
}
