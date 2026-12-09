// Package provider connects fixture workers to the unmodified volume-populator library.
package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"
)

// Provider serializes callbacks and final-binding/cleanup observations per request.
// A cluster Lease serializes controller instances; CAS protects persisted transitions.
type Provider struct {
	RetryLimit                                      int
	ResetImage                                      string
	Now                                             func() time.Time
	Candidate                                       *storage.Options
	TrustPEM                                        []byte
	TrustPath                                       string
	Dynamic                                         dynamic.Interface
	Client                                          kubernetes.Interface
	Store                                           state.Store
	WorkerImage, WorkerServiceAccount, StorageClass string
	WorkerEntrypointConfigMap                       string // converter mode: chart ConfigMap with entrypoint.sh
	WorkerMode                                      string // fixture|converter
	WorkerResources                                 corev1.ResourceRequirements
	WorkerAlwaysPull                                bool
	Resolver                                        source.Resolver
	GuestResolver                                   *source.Resolver
	SourcePullSecretName                            string
	locks                                           requestLocks
}

// observationSafe keeps transient API failures distinct from validated contradictions,
// while preventing raw API diagnostics from reaching tenant events.
func observationSafe(err error) error {
	if err == nil {
		return nil
	}
	_ = diag.Error(err, "observation failed")
	if errors.Is(err, state.ErrRecovery) || apierrors.IsNotFound(err) {
		return state.ErrRecovery
	}
	return errors.New("ObservationUnavailable")
}

func identity(o metav1.Object) state.Identity {
	return state.Identity{Namespace: o.GetNamespace(), Name: o.GetName(), UID: string(o.GetUID())}
}

func pvcLog(pvc *corev1.PersistentVolumeClaim) []interface{} {
	if pvc == nil {
		return []interface{}{"namespace", "", "name", ""}
	}
	return []interface{}{"namespace", pvc.Namespace, "name", pvc.Name, "uid", string(pvc.UID)}
}

func reconcileResult(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

func terminationMessage(t *corev1.ContainerStateTerminated) string {
	if t == nil {
		return ""
	}
	return t.Message
}

func providerRecovery(msg string) error {
	diag.Note(msg)
	return state.ErrRecovery
}

func closedReason(r state.Record, reason string) error {
	keys := []interface{}{
		"reason", reason,
		"namespace", r.Request.Namespace,
		"name", r.Request.Name,
		"uid", r.Request.UID,
		"phase", r.Phase,
		"stage", r.Stage,
	}
	if r.Attempt != nil {
		keys = append(keys, "attempt", r.Attempt.Ordinal)
	}
	if r.Failure != nil {
		keys = append(keys,
			"failureReason", r.Failure.Reason,
			"failureStage", r.Failure.Stage,
			"failureCategory", r.Failure.Category,
			"retryClass", r.Failure.RetryClass,
			"failureObservedAt", r.Failure.ObservedAt,
		)
		if r.Failure.Reason != "" && r.Failure.Reason != reason {
			keys = append(keys, "causedBy", r.Failure.Reason)
		}
	}
	diag.Note("provider returning closed reason", keys...)
	return errors.New(reason)
}

func cleanupPending() error {
	// Expected requeue while owned temps delete; not a recovery failure.
	diag.Info("owned resource cleanup pending; requeue")
	return errors.New("CleanupPending")
}
func safe(err error) error {
	if err == nil {
		return nil
	}
	// Preserve already-safe closed reasons so callers can bubble them to events/logs.
	switch err.Error() {
	case "RetryScheduled", "CleanupPending":
		// Expected requeue after the failure was logged and persisted on the request.
		return err
	case "ObservationUnavailable", "InvalidSource", "CredentialUnavailable", "CredentialRejected",
		"UnsupportedConfiguration", "InsufficientCapacity", "RegistryUnavailable", "StorageUnavailable",
		"WorkerInterrupted", "ConversionFailed", "OutputVerificationFailed", "RetryExhausted",
		"CleanupRequired", "StateRecoveryRequired", "ResultInvalid":
		_ = diag.Error(err, "provider returning closed reason")
		return err
	}
	// Always log the annotated cause; tenant events keep the closed StateRecoveryRequired text.
	_ = diag.Error(err, "provider operation failed; mapping to StateRecoveryRequired")
	return state.ErrRecovery
}

// apiFailure maps Kubernetes API errors to closed reasons without echoing raw messages.
func apiFailure(err error, action string) error {
	if err == nil {
		return nil
	}
	_ = diag.Error(err, "kubernetes API failure", "action", action)
	switch {
	case apierrors.IsNotFound(err):
		return state.ErrRecovery
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err), apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
		return errors.New("UnsupportedConfiguration")
	case apierrors.IsTimeout(err), apierrors.IsServerTimeout(err), apierrors.IsTooManyRequests(err), apierrors.IsServiceUnavailable(err):
		return errors.New("ObservationUnavailable")
	default:
		return state.ErrRecovery
	}
}

// Callbacks supplies only provider functions; library prime lifecycle remains unchanged.
func (p *Provider) Callbacks() *machinery.ProviderFunctionConfig {
	return &machinery.ProviderFunctionConfig{PopulateFn: p.Populate, PopulateCompleteFn: p.Complete, PopulateCleanupFn: p.Cleanup}
}

// Populate admits or resumes a charged attempt and idempotently creates its writer.
func (p *Provider) Populate(ctx context.Context, params machinery.PopulatorParams) error {
	if params.Pvc == nil {
		return providerRecovery("trusted state or resource identity contradiction")
	}
	diag.Debug("reconcile start", append(pvcLog(params.Pvc), "callback", "Populate")...)
	defer p.lockRequest(identity(params.Pvc))()
	err := p.populateLocked(ctx, params)
	diag.Debug("reconcile end", append(pvcLog(params.Pvc), "callback", "Populate", "result", reconcileResult(err))...)
	return err
}

func (p *Provider) populateLocked(ctx context.Context, params machinery.PopulatorParams) error {
	claim, prime, err := p.current(ctx, params)
	if err != nil {
		return safe(err)
	}
	// After successful handoff the library can still call Populate while the
	// original PVC is already Bound. That is a no-op, not StateRecoveryRequired.
	if claim.Spec.VolumeName != "" || claim.Status.Phase == corev1.ClaimBound {
		diag.Debug("populate skipped; original PVC already bound", pvcLog(claim)...)
		return nil
	}
	cm, r, err := p.Store.Admit(ctx, identity(claim), prime)
	if err != nil {
		if errors.Is(err, state.ErrRecovery) {
			if e := p.project(ctx, state.Record{Request: identity(claim), Phase: "failed", Stage: "preflight", Reason: "StateRecoveryRequired", Cleanup: state.Cleanup{Prime: "retained", Finalizer: "retained"}}); e != nil {
				_ = diag.Error(e, "admit recovery projection failed", "namespace", claim.Namespace, "name", claim.Name)
			}
		}
		return safe(err)
	}
	// Schema 2 is not executed. Leave the record and retained output unchanged.
	if r.SchemaVersion == 2 {
		return providerRecovery("trusted state or resource identity contradiction")
	}
	if r.Result != nil {
		return nil
	}
	if r.Attempt != nil && r.Attempt.State == "failed" {
		advanced, e := p.retryAttempt(ctx, cm, r, claim, prime, params)
		if e != nil {
			return e
		}
		if !advanced {
			return closedReason(r, r.Reason)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return safe(err)
		}
	}
	if r.Attempt == nil {
		if p.ResetImage != "" {
			r.Retry = &state.Retry{Version: 1, ResetImage: p.ResetImage, ServiceAccount: p.WorkerServiceAccount}
			r.Cycle.RetryLimit = p.RetryLimit
		}
		if err := r.ReserveAt(p.now()); err != nil {
			return safe(err)
		}
		if err = p.selectInvocation(&r, claim, prime, params); err != nil {
			return safe(err)
		}
		if err = p.freezeTrust(ctx, &r); err != nil {
			return safe(err)
		}
		cm, r, err = p.persist(ctx, cm, r)
		if err != nil {
			return safe(err)
		}
	}
	if r.Attempt.Invocation == nil {
		return safe(fmt.Errorf("missing frozen worker invocation: %w", state.ErrRecovery))
	}
	if r.Input == nil {
		if r.Retry != nil {
			params, err = p.liveParams(ctx, claim, prime)
			if err != nil {
				return err
			}
		}
		var input api.BootcImage
		reason := ""
		if params.Unstructured == nil || runtime.DefaultUnstructuredConverter.FromUnstructured(params.Unstructured.Object, &input) != nil || input.Namespace != claim.Namespace || input.UID == "" {
			reason = "InvalidSource"
		}
		// Capture readable inputs even when storage admission subsequently fails.
		if reason == "" && r.Retry != nil {
			_, e := p.observeInput(ctx, &r, input, false)
			if errors.Is(e, errCredentialRead) || errors.Is(e, state.ErrRecovery) {
				return providerRecovery("trusted state or resource identity contradiction")
			}
		}
		if reason != "" && r.Retry != nil && params.Unstructured == nil && claim.Spec.DataSourceRef != nil {
			r.InputObservation = &state.InputObservation{Source: state.SourceObservation{State: "missing", Namespace: claim.Namespace, Name: claim.Spec.DataSourceRef.Name}, Selection: state.SelectionObservation{Mode: "anonymous"}, Credential: state.CredentialObservation{State: "anonymous"}, ObservedAt: p.now().UTC().Format(time.RFC3339)}
		}
		if reason == "" && !p.storageAllowed(claim, prime, params, r) {
			reason = "UnsupportedConfiguration"
			if r.StorageAdmission() != nil && r.StorageAdmission().Failure != nil {
				reason = r.StorageAdmission().Failure.Reason
			}
		}
		if reason == "" {
			_, err = p.preflight(ctx, &r, input)
			if errors.Is(err, errCredentialRead) {
				return safe(err)
			}
			if err != nil {
				reason = err.Error()
			}
		}
		if reason == "" && r.StorageAdmission() != nil {
			profile := r.StorageAdmission().Profile
			if profile == nil || r.Input == nil || profile.SizingVersion != 2 && r.Input.ResolvedDigest != profile.SourceDigest {
				r.Input = nil
				reason = "UnsupportedConfiguration"
			}
		}
		if reason != "" {
			r.Stage = "preflight"
			r.FailAt(reason, p.now())
			if _, _, err = p.persist(ctx, cm, r); err != nil {
				return err
			}
			return closedReason(r, reason)
		}
		r.Stage, r.Reason = "provisioning", "Provisioning"
		cm, r, err = p.persist(ctx, cm, r)
		if err != nil {
			return err
		}
	}
	if r.Retry != nil && r.Retry.Previous != nil && r.Attempt.State == "reserved" {
		ready, e := p.resetOutput(ctx, cm, r, claim, prime)
		if e != nil {
			return e
		}
		if !ready {
			return cleanupPending()
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return safe(err)
		}
	}
	if err = p.checkMeasuredStorage(ctx, r); err != nil {
		return err
	}
	if r.Attempt.Scratch == nil {
		desired := p.scratch(r)
		name := desired.Name
		scratch, e := p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(e) {
			scratch, e = p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Get(ctx, name, metav1.GetOptions{})
		}
		if e != nil {
			return safe(e)
		}
		if !p.scratchMatches(scratch, desired) {
			return providerRecovery("trusted state or resource identity contradiction")
		}
		id := identity(scratch)
		r.Attempt.Scratch = &id
		r.Cleanup.Scratch = "pending"
		cm, r, err = p.persist(ctx, cm, r)
		if err != nil {
			return err
		}
	}
	liveScratch, e := p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{})
	if e != nil {
		return safe(e)
	}
	if identity(liveScratch) != *r.Attempt.Scratch || liveScratch.DeletionTimestamp != nil || !p.scratchMatches(liveScratch, p.scratch(r)) {
		return providerRecovery("trusted state or resource identity contradiction")
	}
	if r.SchemaVersion != 1 {
		return providerRecovery("trusted state or resource identity contradiction")
	}
	desired := p.desiredWorker(r)
	pod, e := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		// Once a UID is bound, a disappeared writer is never recreated from the same reservation.
		if r.Attempt.Worker != nil {
			r.FailAt("WorkerInterrupted", p.now())
			_, _, err = p.persist(ctx, cm, r)
			return err
		}
		pod, e = p.Client.CoreV1().Pods(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	}
	if e != nil {
		return apiFailure(e, "create-worker")
	}
	if !p.workerMatches(pod, desired) || r.Attempt.Worker != nil && r.Attempt.Worker.UID != string(pod.UID) {
		klog.ErrorS(nil, "worker pod does not match desired converter/fixture shape", "pod", pod.Name, "uid", pod.UID, "mode", p.mode())
		return providerRecovery("trusted state or resource identity contradiction")
	}
	if r.Attempt.Worker == nil {
		id := identity(pod)
		r.Attempt.Worker = &id
		r.Attempt.State = "running"
		r.Cleanup.Worker = "pending"
		r.Stage, r.Reason = podDiagnostic(pod)
		cm, r, err = p.persist(ctx, cm, r)
		if err != nil {
			return err
		}
	}
	return p.project(ctx, r)
}

func (p *Provider) storageAllowed(claim, prime *corev1.PersistentVolumeClaim, params machinery.PopulatorParams, records ...state.Record) bool {
	if len(records) > 0 && records[0].StorageAdmission() != nil {
		admission := records[0].StorageAdmission()
		if admission != nil {
			return admission.Valid() && admission.Profile != nil && admission.Profile.ClaimsMatch(claim, prime, params.StorageClass)
		}
	}
	class := p.StorageClass
	if len(records) > 0 {
		r := records[0]
		if r.Attempt != nil && r.Attempt.Invocation != nil {
			class = r.Attempt.Invocation.StorageClass
		}
	}

	if params.StorageClass == nil || params.StorageClass.Name != class || claim.Spec.StorageClassName == nil || *claim.Spec.StorageClassName != class || prime.Spec.StorageClassName == nil || *prime.Spec.StorageClassName != class {
		return false
	}
	if p.mode() == worker.ModeConverter {
		if claim.Spec.VolumeMode != nil && *claim.Spec.VolumeMode != corev1.PersistentVolumeFilesystem && *claim.Spec.VolumeMode != corev1.PersistentVolumeBlock {
			return false
		}
	} else if claim.Spec.VolumeMode != nil && *claim.Spec.VolumeMode != corev1.PersistentVolumeFilesystem {
		return false
	}
	if !storage.SharedOutputAccess(claim, prime) {
		return false
	}
	size := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	if p.mode() == worker.ModeConverter {
		return size.Cmp(resource.MustParse("1Gi")) >= 0
	}
	return size.Cmp(resource.MustParse("1Gi")) == 0
}
func (p *Provider) scratchMatches(actual, desired *corev1.PersistentVolumeClaim) bool {
	if actual.Name != desired.Name || actual.Namespace != desired.Namespace || len(actual.OwnerReferences) != 0 || actual.Spec.StorageClassName == nil || desired.Spec.StorageClassName == nil || *actual.Spec.StorageClassName != *desired.Spec.StorageClassName || len(actual.Spec.AccessModes) != 1 || actual.Spec.AccessModes[0] != corev1.ReadWriteOnce || !sameVolumeMode(actual.Spec.VolumeMode, desired.Spec.VolumeMode) {
		return false
	}
	for k, v := range desired.Labels {
		if actual.Labels[k] != v {
			return false
		}
	}
	for k, v := range desired.Annotations {
		if actual.Annotations[k] != v {
			return false
		}
	}
	q := actual.Spec.Resources.Requests[corev1.ResourceStorage]
	want := desired.Spec.Resources.Requests[corev1.ResourceStorage]
	return q.Cmp(want) == 0 && actual.Spec.DataSource == nil && actual.Spec.DataSourceRef == nil
}
func (p *Provider) current(ctx context.Context, params machinery.PopulatorParams) (*corev1.PersistentVolumeClaim, *corev1.PersistentVolumeClaim, error) {
	if params.Pvc == nil || params.PvcPrime == nil || params.Pvc.Namespace == p.Store.Namespace || params.PvcPrime.Namespace != p.Store.Namespace {
		return nil, nil, providerRecovery("populate parameter identity contradiction")
	}
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(params.Pvc.Namespace).Get(ctx, params.Pvc.Name, metav1.GetOptions{})
	if err != nil {
		return nil, nil, err
	}
	prime, err := p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Get(ctx, params.PvcPrime.Name, metav1.GetOptions{})
	if err != nil {
		return nil, nil, err
	}
	if claim.UID != params.Pvc.UID || prime.UID != params.PvcPrime.UID || claim.DeletionTimestamp != nil || prime.DeletionTimestamp != nil {
		return nil, nil, providerRecovery("populate parameter identity contradiction")
	}
	return claim, prime, nil
}

// Complete accepts only the recorded UID and invocation, then durably saves success evidence.
func (p *Provider) Complete(ctx context.Context, params machinery.PopulatorParams) (bool, error) {
	if params.Pvc == nil {
		return false, providerRecovery("trusted state or resource identity contradiction")
	}
	diag.Debug("reconcile start", append(pvcLog(params.Pvc), "callback", "Complete")...)
	defer p.lockRequest(identity(params.Pvc))()
	done, err := p.completeLocked(ctx, params)
	diag.Debug("reconcile end", append(pvcLog(params.Pvc), "callback", "Complete", "done", done, "result", reconcileResult(err))...)
	return done, err
}

func (p *Provider) completeLocked(ctx context.Context, params machinery.PopulatorParams) (bool, error) {
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		return false, safe(err)
	}
	if r.Retry != nil && r.Result == nil && (r.Attempt == nil || r.Attempt.State == "failed" || r.Attempt.State == "reserved") {
		return false, p.populateLocked(ctx, params)
	}
	if r.SchemaVersion != 1 {
		return false, providerRecovery("trusted state or resource identity contradiction")
	}
	if r.Phase == "failed" {
		return false, closedReason(r, r.Reason)
	}
	if r.Result != nil {
		return true, nil
	}
	if r.Attempt == nil || r.Attempt.Worker == nil || r.Input == nil {
		return false, providerRecovery("trusted state or resource identity contradiction")
	}
	pod, err := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
	if err != nil {
		return false, safe(err)
	}
	if identity(pod) != *r.Attempt.Worker || !p.workerMatches(pod, p.desiredWorker(r)) {
		return false, providerRecovery("trusted state or resource identity contradiction")
	}
	if pod.DeletionTimestamp != nil {
		return false, providerRecovery("trusted state or resource identity contradiction")
	}
	var termination *corev1.ContainerStateTerminated
	wantContainer := worker.WorkerContainerName(p.mode())
	for _, status := range pod.Status.ContainerStatuses {
		if status.Name == wantContainer {
			termination = status.State.Terminated
		}
	}
	if termination == nil && pod.Status.Phase != corev1.PodFailed && pod.Status.Phase != corev1.PodSucceeded {
		return false, p.observePodDiagnostic(ctx, cm, r, pod)
	}
	// Container termination and aggregate Pod phase can arrive in separate status updates.
	// A valid zero-exit outcome while phase is still nonterminal is not a failed attempt.
	if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
		return false, nil
	}
	exitCode := int32(-1)
	if termination != nil {
		exitCode = termination.ExitCode
	}
	diag.Info("observed worker terminal",
		"namespace", r.Request.Namespace,
		"name", r.Request.Name,
		"uid", r.Request.UID,
		"worker", pod.Name,
		"workerPhase", string(pod.Status.Phase),
		"exitCode", exitCode,
		"terminationMessageBytes", len(terminationMessage(termination)),
	)
	outcome, decodeErr := protocol.Outcome{}, protocol.ErrInvalid
	if termination != nil {
		msg := []byte(termination.Message)
		// Privileged converters remount host /dev and can leave /dev/termination-log empty.
		// Recover a closed success outcome from the entrypoint log line when exit is 0.
		if len(bytes.TrimSpace(msg)) == 0 && termination.ExitCode == 0 && p.mode() == worker.ModeConverter {
			if recovered, ok := p.recoverConverterSuccessFromLogs(ctx, r, wantContainer); ok {
				msg = recovered
				diag.Note("recovered empty termination message from worker logs",
					"namespace", r.Request.Namespace, "name", r.Request.Name, "worker", r.Attempt.Worker.Name)
			}
		}
		outcome, decodeErr = protocol.Decode(msg)
	}
	successful := termination != nil && decodeErr == nil && outcome.Outcome == "succeeded" && termination.ExitCode == 0 && pod.Status.Phase == corev1.PodSucceeded
	if !successful {
		reason := "ResultInvalid"
		if decodeErr == nil && outcome.Outcome == "failed" {
			r.Stage = outcome.Stage
			reason = outcome.Category
			if reason == "InternalError" {
				reason = "StateRecoveryRequired"
			}
		}
		if termination == nil {
			reason = "StateRecoveryRequired"
			if pod.Status.Reason == "Evicted" {
				reason = "WorkerInterrupted"
			}
		}
		r.FailAt(reason, p.now())
		if decodeErr == nil && outcome.Outcome == "failed" {
			r.Failure.Category = outcome.Category
		}
		exitCode := int32(-1)
		if termination != nil {
			exitCode = termination.ExitCode
		}
		diag.Note("worker attempt failed",
			"namespace", r.Request.Namespace,
			"name", r.Request.Name,
			"uid", r.Request.UID,
			"worker", r.Attempt.Worker.Name,
			"reason", reason,
			"stage", r.Stage,
			"exitCode", exitCode,
			"podPhase", string(pod.Status.Phase),
		)
		p.logWorkerTail(ctx, r, wantContainer)
		if _, _, err = p.persist(ctx, cm, r); err != nil {
			return false, err
		}
		return false, closedReason(r, reason)
	}
	_, prime, err := p.current(ctx, params)
	if err != nil {
		return false, safe(err)
	}
	if string(prime.UID) != r.Prime.UID || prime.Annotations[state.Prefix+"request-record-uid"] != string(cm.UID) || prime.Spec.VolumeName == "" {
		return false, providerRecovery("trusted state or resource identity contradiction")
	}
	pv, err := p.Client.CoreV1().PersistentVolumes().Get(ctx, prime.Spec.VolumeName, metav1.GetOptions{})
	if err != nil {
		return false, safe(err)
	}
	if pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != prime.UID || pv.Spec.ClaimRef.Name != prime.Name || pv.Spec.ClaimRef.Namespace != prime.Namespace {
		return false, providerRecovery("trusted state or resource identity contradiction")
	}
	r.Prime.PV = &state.PVIdentity{Name: pv.Name, UID: string(pv.UID)}
	r.Result = &state.Result{AttemptSequence: r.Attempt.Sequence, WorkerUID: r.Attempt.Worker.UID, SourceUID: r.Input.Source.UID, ResolvedDigest: r.Input.ResolvedDigest, PrimeUID: r.Prime.UID, PV: *r.Prime.PV, Verified: true, Outcome: "succeeded", Stage: "verifying", Category: "Success", ObservedAt: time.Now().UTC().Format(time.RFC3339)}
	r.Attempt.State = "verified"
	r.Stage = "binding"
	r.Reason = "Binding"
	if _, _, err = p.persist(ctx, cm, r); err != nil {
		return false, err
	}
	return true, nil
}

// persist writes the request ConfigMap then projects tenant PVC annotations and
// events so every recorded population phase/stage/reason revision is visible.
func (p *Provider) persist(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, error) {
	if _, err := p.Store.Save(ctx, cm, r); err != nil {
		return cm, r, safe(err)
	}
	cm, r, err := p.Store.Load(ctx, r.Request)
	if err != nil {
		return cm, r, safe(err)
	}
	return cm, r, p.project(ctx, r)
}

func (p *Provider) project(ctx context.Context, r state.Record) error {
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return safe(err)
	}
	if string(claim.UID) != r.Request.UID {
		return providerRecovery("trusted state or resource identity contradiction")
	}
	copy := claim.DeepCopy()
	if copy.Annotations == nil {
		copy.Annotations = map[string]string{}
	}
	fields := map[string]string{"phase": r.Phase, "stage": r.Stage, "reason": r.Reason, "retryable": "false", "cleanup": "pending"}
	if r.Cycle.NextRetryAt != "" {
		fields["retryable"] = "true"
		fields["next-retry-at"] = r.Cycle.NextRetryAt
	}
	if r.Cleanup.Worker == "complete" && r.Cleanup.Scratch == "complete" && (r.Cleanup.Credentials == "complete" || r.Cleanup.Credentials == "not-created") && r.Cleanup.Prime == "complete" && r.Cleanup.Finalizer == "complete" {
		fields["cleanup"] = "complete"
	}
	if r.Cleanup.Prime == "retained" || r.Cleanup.Finalizer == "retained" {
		fields["cleanup"] = "manual-intervention"
	}
	if r.CleanupDiagnostic != nil {
		fields["cleanup-reason"] = r.CleanupDiagnostic.Reason
		if r.CleanupDiagnostic.Reason != "CleanupPending" {
			fields["cleanup"] = "manual-intervention"
		}
	}
	if r.Attempt != nil {
		fields["attempt-number"] = strconv.Itoa(r.Attempt.Ordinal)
		if r.Attempt.Worker != nil {
			fields["attempt"] = r.Attempt.Worker.UID
		}
	}
	if r.StorageAdmission() != nil {
		f := r.CapacityFailure()
		if f != nil && f.Reason == "InsufficientCapacity" {
			fields["capacity-volume"] = f.Volume
			fields["capacity-required-bytes"] = strconv.FormatInt(f.RequiredBytes, 10)
			fields["capacity-available-bytes"] = strconv.FormatInt(f.AvailableBytes, 10)
		}
	}
	emitPopulation := diagnosticTransition(claim.Annotations, fields)
	emitCleanup := r.CleanupDiagnostic != nil && claim.Annotations[state.Prefix+"cleanup-reason"] != r.CleanupDiagnostic.Reason
	changed := emitPopulation || emitCleanup
	for k, v := range fields {
		if copy.Annotations[state.Prefix+k] != v {
			copy.Annotations[state.Prefix+k] = v
			changed = true
		}
	}
	for _, k := range []string{"cleanup-reason", "attempt", "attempt-number", "next-retry-at", "capacity-volume", "capacity-required-bytes", "capacity-available-bytes"} {
		if _, ok := fields[k]; !ok {
			if _, exists := copy.Annotations[state.Prefix+k]; exists {
				delete(copy.Annotations, state.Prefix+k)
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	_, err = p.Client.CoreV1().PersistentVolumeClaims(copy.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
	if err != nil {
		return safe(err)
	}
	if emitPopulation {
		diag.Info("population state change",
			"namespace", r.Request.Namespace,
			"name", r.Request.Name,
			"uid", r.Request.UID,
			"phase", r.Phase,
			"stage", r.Stage,
			"reason", r.Reason,
			"attempt", fields["attempt-number"],
			"previousPhase", claim.Annotations[state.Prefix+"phase"],
			"previousStage", claim.Annotations[state.Prefix+"stage"],
			"previousReason", claim.Annotations[state.Prefix+"reason"],
		)
		now := metav1.Now()
		eventType := corev1.EventTypeNormal
		if populationEventWarning(r) {
			eventType = corev1.EventTypeWarning
		}
		_, err = p.Client.CoreV1().Events(copy.Namespace).Create(ctx, &corev1.Event{ObjectMeta: metav1.ObjectMeta{Name: "bootc-" + strconv.FormatInt(now.UnixNano(), 10), Namespace: copy.Namespace}, InvolvedObject: corev1.ObjectReference{APIVersion: "v1", Kind: "PersistentVolumeClaim", Namespace: copy.Namespace, Name: copy.Name, UID: copy.UID}, Reason: r.Reason, Message: populationMessage(r), Type: eventType, Source: corev1.EventSource{Component: "bootc-volume-populator"}, FirstTimestamp: now, LastTimestamp: now, Count: 1}, metav1.CreateOptions{})
	}
	if emitCleanup {
		now := metav1.Now()
		reason := "CleanupRequired"
		eventType := corev1.EventTypeWarning
		if r.CleanupDiagnostic.Reason == "CleanupPending" {
			reason = "CleanupPending"
			eventType = corev1.EventTypeNormal
		}
		_, eventErr := p.Client.CoreV1().Events(copy.Namespace).Create(ctx, &corev1.Event{ObjectMeta: metav1.ObjectMeta{Name: "bootc-cleanup-" + strconv.FormatInt(now.UnixNano(), 10), Namespace: copy.Namespace}, InvolvedObject: corev1.ObjectReference{APIVersion: "v1", Kind: "PersistentVolumeClaim", Namespace: copy.Namespace, Name: copy.Name, UID: copy.UID}, Reason: reason, Message: "Cleanup observation: " + r.CleanupDiagnostic.Reason + "; inspect the trusted request record and cleanup-recovery documentation", Type: eventType, Source: corev1.EventSource{Component: "bootc-volume-populator"}, FirstTimestamp: now, LastTimestamp: now, Count: 1}, metav1.CreateOptions{})
		err = errors.Join(err, eventErr)
	}
	return safe(err)
}

// Cleanup deletes only identity-checked provider resources and reports pending deletion.
func (p *Provider) Cleanup(ctx context.Context, params machinery.PopulatorParams) error {
	if params.Pvc == nil {
		return providerRecovery("trusted state or resource identity contradiction")
	}
	diag.Debug("reconcile start", append(pvcLog(params.Pvc), "callback", "Cleanup")...)
	defer p.lockRequest(identity(params.Pvc))()
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		err = safe(err)
		diag.Debug("reconcile end", append(pvcLog(params.Pvc), "callback", "Cleanup", "result", reconcileResult(err))...)
		return err
	}
	err = p.cleanup(ctx, cm, r)
	diag.Debug("reconcile end", append(pvcLog(params.Pvc), "callback", "Cleanup", "result", reconcileResult(err))...)
	return err
}
func (p *Provider) cleanup(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if r.Retry != nil && r.Retry.Reset != nil && !r.Retry.Reset.Removed {
		var err error
		cm, r, err = p.cleanupReset(ctx, cm, r)
		if err != nil {
			return err
		}
	}
	if r.SchemaVersion != 1 {
		return providerRecovery("trusted state or resource identity contradiction")
	}
	if r.Attempt == nil || (r.Cleanup.Worker == "complete" && r.Cleanup.Scratch == "complete" && (r.Cleanup.Credentials == "complete" || r.Cleanup.Credentials == "not-created")) {
		return nil
	}
	var err error
	cm, r, err = p.recoverResources(ctx, cm, r)
	if err != nil {
		return safe(err)
	}
	if r.Attempt.Worker != nil && r.Attempt.WritersStoppedAt == "" {
		pod, e := p.Client.CoreV1().Pods(r.Attempt.Worker.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
		if e != nil || identity(pod) != *r.Attempt.Worker || !p.workerMatches(pod, p.desiredWorker(r)) {
			return providerRecovery("trusted state or resource identity contradiction")
		}
		wantContainer := worker.WorkerContainerName(p.mode())
		if (pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed) || len(pod.Status.ContainerStatuses) != 1 || pod.Status.ContainerStatuses[0].Name != wantContainer || pod.Status.ContainerStatuses[0].State.Terminated == nil {
			if r.Attempt.Invocation == nil || r.Attempt.Invocation.StopVersion != 1 || !hasWriterFinalizer(pod) {
				return providerRecovery("trusted state or resource identity contradiction")
			}
			if r.Attempt.StopRequestedAt == "" {
				r.Attempt.StopRequestedAt = p.now().UTC().Format(time.RFC3339)
				if _, e = p.Store.Save(ctx, cm, r); e != nil {
					return safe(e)
				}
			}
			if pod.DeletionTimestamp != nil && r.Attempt.StopRequestedAt != "" {
				stoppedAt, parseErr := time.Parse(time.RFC3339, r.Attempt.StopRequestedAt)
				terminal := pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
				if terminal || pod.Spec.NodeName == "" || parseErr == nil && p.now().Sub(stoppedAt) >= 2*time.Minute {
					return providerRecovery("trusted state or resource identity contradiction")
				}
			}
			if pod.DeletionTimestamp == nil {
				uid, rv := pod.UID, pod.ResourceVersion
				if e = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); e != nil {
					return safe(e)
				}
			}
			return cleanupPending()
		}
		r.Attempt.WritersStoppedAt = p.now().UTC().Format(time.RFC3339)
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return safe(e)
		}
		cm, r, e = p.Store.Load(ctx, r.Request)
		if e != nil {
			return safe(e)
		}
	}
	pending := false
	if r.Attempt != nil && r.Attempt.Worker != nil && r.Cleanup.Worker != "complete" {
		id := r.Attempt.Worker
		pod, err := p.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			r.Cleanup.Worker = "complete"
		} else if err != nil {
			return safe(err)
		} else {
			if identity(pod) != *id || !p.workerMatches(pod, p.desiredWorker(r)) {
				return providerRecovery("trusted state or resource identity contradiction")
			}
			if hasWriterFinalizer(pod) {
				copy := pod.DeepCopy()
				copy.Finalizers = nil
				for _, f := range pod.Finalizers {
					if f != worker.WriterFinalizer {
						copy.Finalizers = append(copy.Finalizers, f)
					}
				}
				pod, err = p.Client.CoreV1().Pods(id.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
				if err != nil {
					return safe(err)
				}
			}
			uid := types.UID(id.UID)
			rv := pod.ResourceVersion
			if err := p.Client.CoreV1().Pods(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); err != nil && !apierrors.IsNotFound(err) {
				return safe(err)
			}
			pending = true
		}
	}
	if !pending && r.Cleanup.Credentials != "complete" && r.Cleanup.Credentials != "not-created" {
		r.Cleanup.Credentials = "complete"
	}
	if !pending {
		trustPending, e := p.deleteOwnedTrust(ctx, r)
		if e != nil {
			return safe(e)
		}
		pending = trustPending
	}
	if !pending && r.Attempt != nil && r.Attempt.Scratch != nil && r.Cleanup.Scratch != "complete" {
		id := r.Attempt.Scratch
		pvc, err := p.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			r.Cleanup.Scratch = "complete"
		} else if err != nil {
			return safe(err)
		} else {
			if identity(pvc) != *id || !p.scratchMatches(pvc, p.scratch(r)) {
				return providerRecovery("trusted state or resource identity contradiction")
			}
			uid := types.UID(id.UID)
			rv := pvc.ResourceVersion
			if err := p.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); err != nil && !apierrors.IsNotFound(err) {
				return safe(err)
			}
			pending = true
		}
	}
	if _, err := p.Store.Save(ctx, cm, r); err != nil {
		return safe(err)
	}
	if pending {
		return cleanupPending()
	}
	return nil
}

func (p *Provider) lockRequest(request state.Identity) func() {
	return p.locks.lock(state.Name("request", p.Store.InstallationID, request.Namespace, request.UID, 0))
}

func sameVolumeMode(a, b *corev1.PersistentVolumeMode) bool {
	av, bv := corev1.PersistentVolumeFilesystem, corev1.PersistentVolumeFilesystem
	if a != nil {
		av = *a
	}
	if b != nil {
		bv = *b
	}
	return av == bv
}

func (p *Provider) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

var requestUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (p *Provider) selectInvocation(r *state.Record, claim, prime *corev1.PersistentVolumeClaim, params machinery.PopulatorParams) error {
	_ = prime
	_ = params
	r.SchemaVersion = 1
	inv := &state.Invocation{
		StopVersion:      1,
		Image:            p.WorkerImage,
		ServiceAccount:   p.WorkerServiceAccount,
		StorageClass:     p.StorageClass,
		InsecureRegistry: p.Resolver.Insecure,
		WorkerMode:       p.mode(),
		OutputMode:       worker.OutputModeForClaim(claim),
	}
	// Converter entrypoint requires a UUID run id; cluster PVC UIDs are UUIDs.
	// Unit fixtures often use short names — omit rather than poison Valid().
	if p.mode() == worker.ModeConverter && requestUUID.MatchString(r.Request.UID) {
		inv.RunID = r.Request.UID
	}
	r.Attempt.Invocation = inv
	bundle, err := p.currentTrust()
	if err != nil {
		return err
	}
	if len(bundle) > 0 {
		r.Attempt.Invocation.TrustSHA256 = source.TrustFingerprint(bundle)
	}
	return nil
}

func (p *Provider) mode() string {
	if p.WorkerMode == worker.ModeConverter {
		return worker.ModeConverter
	}
	return "fixture"
}

// logWorkerTail captures a short operator-visible slice of worker stderr/stdout
// before the pod is deleted. Never include Secret bodies; worker logs must not
// print credentials.
func (p *Provider) logWorkerTail(ctx context.Context, r state.Record, container string) {
	raw, err := p.workerLogBytes(ctx, r, container, 80)
	if err != nil {
		_ = diag.Error(err, "worker log fetch failed",
			"namespace", r.Request.Namespace,
			"name", r.Request.Name,
			"worker", r.Attempt.Worker.Name,
		)
		return
	}
	const max = 4096
	text := string(raw)
	if len(text) > max {
		text = text[len(text)-max:]
	}
	diag.Note("worker failure log tail",
		"namespace", r.Request.Namespace,
		"name", r.Request.Name,
		"uid", r.Request.UID,
		"worker", r.Attempt.Worker.Name,
		"log", text,
	)
}

func (p *Provider) workerLogBytes(ctx context.Context, r state.Record, container string, tail int64) ([]byte, error) {
	if r.Attempt == nil || r.Attempt.Worker == nil || r.Attempt.Worker.Name == "" {
		return nil, errors.New("worker identity missing")
	}
	return p.Client.CoreV1().Pods(r.Attempt.Worker.Namespace).GetLogs(r.Attempt.Worker.Name, &corev1.PodLogOptions{Container: container, TailLines: &tail}).Do(ctx).Raw()
}

// recoverConverterSuccessFromLogs synthesizes the closed success outcome when the
// privileged worker wiped its termination file but logged verifying success.
func (p *Provider) recoverConverterSuccessFromLogs(ctx context.Context, r state.Record, container string) ([]byte, bool) {
	raw, err := p.workerLogBytes(ctx, r, container, 200)
	if err != nil {
		_ = diag.Error(err, "converter success log recovery failed",
			"namespace", r.Request.Namespace, "name", r.Request.Name, "worker", r.Attempt.Worker.Name)
		return nil, false
	}
	if !strings.Contains(string(raw), "stage=verifying succeeded") {
		return nil, false
	}
	return []byte(`{"schemaVersion":1,"outcome":"succeeded","stage":"verifying","category":"Success"}`), true
}

func (p *Provider) desiredWorker(r state.Record) *corev1.Pod {
	pod := worker.DesiredPod(r, p.mode(), p.WorkerImage, p.WorkerServiceAccount, p.SourcePullSecretName, p.WorkerEntrypointConfigMap, p.WorkerResources)
	if p.WorkerAlwaysPull && len(pod.Spec.Containers) > 0 {
		pod.Spec.Containers[0].ImagePullPolicy = corev1.PullAlways
	}
	return pod
}

func (p *Provider) desiredReset(r state.Record) *corev1.Pod {
	pod := worker.ResetPod(r)
	if p.WorkerAlwaysPull && len(pod.Spec.Containers) > 0 {
		pod.Spec.Containers[0].ImagePullPolicy = corev1.PullAlways
	}
	return pod
}

func (p *Provider) workerMatches(actual, expected *corev1.Pod) bool {
	return worker.MatchesMode(p.mode(), actual, expected)
}
