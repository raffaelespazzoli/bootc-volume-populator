// Package provider connects the fixture worker to the unmodified volume-populator library.
package provider

import (
	"context"
	"errors"
	"strconv"
	"time"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
)

// Provider serializes callbacks and final-binding/cleanup observations per request.
// A cluster Lease serializes controller instances; CAS protects persisted transitions.
type Provider struct {
	Client                                          kubernetes.Interface
	Store                                           state.Store
	WorkerImage, WorkerServiceAccount, StorageClass string
	Resolver                                        source.Resolver
	SourcePullSecretName                            string
	CredentialKey                                   credentials.Key
	locks                                           requestLocks
}

func identity(o metav1.Object) state.Identity {
	return state.Identity{Namespace: o.GetNamespace(), Name: o.GetName(), UID: string(o.GetUID())}
}
func safe(err error) error {
	if err == nil {
		return nil
	}
	return state.ErrRecovery
}

// Callbacks supplies only provider functions; library prime lifecycle remains unchanged.
func (p *Provider) Callbacks() *machinery.ProviderFunctionConfig {
	return &machinery.ProviderFunctionConfig{PopulateFn: p.Populate, PopulateCompleteFn: p.Complete, PopulateCleanupFn: p.Cleanup}
}

// Populate admits one charged fixture attempt and idempotently creates its writer.
func (p *Provider) Populate(ctx context.Context, params machinery.PopulatorParams) error {
	if params.Pvc == nil {
		return state.ErrRecovery
	}
	defer p.lockRequest(identity(params.Pvc))()
	claim, prime, err := p.current(ctx, params)
	if err != nil {
		return safe(err)
	}
	if claim.Spec.VolumeName != "" || claim.Status.Phase == corev1.ClaimBound {
		return state.ErrRecovery
	}
	cm, r, err := p.Store.Admit(ctx, identity(claim), prime)
	if err != nil {
		return safe(err)
	}
	if r.Result == nil && r.InputObservation != nil && r.InputObservation.Credential.State != "anonymous" && r.InputObservation.CheckKey(p.CredentialKey) != nil {
		return state.ErrRecovery
	}
	if r.Phase == "failed" {
		_ = p.project(ctx, r)
		return errors.New(r.Reason)
	}
	if r.Result != nil {
		return nil
	}
	if r.Attempt == nil {
		if err := r.Reserve(); err != nil {
			return err
		}
		r.Attempt.Invocation = &state.Invocation{Image: p.WorkerImage, ServiceAccount: p.WorkerServiceAccount, StorageClass: p.StorageClass, InsecureRegistry: p.Resolver.Insecure}
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return safe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return safe(err)
		}
	}
	if r.Attempt.Invocation == nil {
		return state.ErrRecovery
	}
	var selected *corev1.Secret
	if r.Input == nil {
		var input api.BootcImage
		reason := ""
		if params.Unstructured == nil || runtime.DefaultUnstructuredConverter.FromUnstructured(params.Unstructured.Object, &input) != nil || input.Namespace != claim.Namespace || input.UID == "" {
			reason = "InvalidSource"
		}
		if reason == "" && !p.storageAllowed(claim, prime, params) {
			reason = "UnsupportedConfiguration"
		}
		if reason == "" {
			selected, err = p.preflight(ctx, &r, input)
			if errors.Is(err, errCredentialRead) {
				return safe(err)
			}
			if err != nil {
				reason = err.Error()
			}
		}
		if reason != "" {
			r.Fail(reason)
			if _, err = p.Store.Save(ctx, cm, r); err != nil {
				return safe(err)
			}
			_ = p.project(ctx, r)
			return errors.New(reason)
		}
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return safe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return safe(err)
		}
	}
	if r.Input.Credential.Mode == "explicit" {
		if err = p.ensureCopy(ctx, &r, selected); err != nil {
			return err
		}
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return safe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return safe(err)
		}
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
			return state.ErrRecovery
		}
		id := identity(scratch)
		r.Attempt.Scratch = &id
		r.Cleanup.Scratch = "pending"
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return safe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return safe(err)
		}
	}
	liveScratch, e := p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{})
	if e != nil {
		return safe(e)
	}
	if identity(liveScratch) != *r.Attempt.Scratch || liveScratch.DeletionTimestamp != nil || !p.scratchMatches(liveScratch, p.scratch(r)) {
		return state.ErrRecovery
	}
	desired := worker.Pod(r, p.WorkerImage, p.WorkerServiceAccount)
	pod, e := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		// Once a UID is bound, a disappeared writer is never recreated from the same reservation.
		if r.Attempt.Worker != nil {
			r.Fail("WorkerInterrupted")
			_, err = p.Store.Save(ctx, cm, r)
			return safe(err)
		}
		pod, e = p.Client.CoreV1().Pods(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	}
	if e != nil {
		return safe(e)
	}
	if !worker.Matches(pod, desired) || r.Attempt.Worker != nil && r.Attempt.Worker.UID != string(pod.UID) {
		return state.ErrRecovery
	}
	if r.Attempt.Worker == nil {
		id := identity(pod)
		r.Attempt.Worker = &id
		r.Attempt.State = "running"
		r.Cleanup.Worker = "pending"
		r.Stage = "converting"
		r.Reason = "Converting"
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return safe(err)
		}
	}
	return p.project(ctx, r)
}

func (p *Provider) storageAllowed(claim, prime *corev1.PersistentVolumeClaim, params machinery.PopulatorParams) bool {
	if params.StorageClass == nil || params.StorageClass.Name != p.StorageClass || claim.Spec.StorageClassName == nil || *claim.Spec.StorageClassName != p.StorageClass || prime.Spec.StorageClassName == nil || *prime.Spec.StorageClassName != p.StorageClass {
		return false
	}
	if claim.Spec.VolumeMode != nil && *claim.Spec.VolumeMode != corev1.PersistentVolumeFilesystem {
		return false
	}
	if len(claim.Spec.AccessModes) != 1 || claim.Spec.AccessModes[0] != corev1.ReadWriteOnce {
		return false
	}
	size := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	return size.Cmp(resource.MustParse("1Gi")) == 0
}
func (p *Provider) scratchMatches(actual, desired *corev1.PersistentVolumeClaim) bool {
	if actual.Name != desired.Name || actual.Namespace != desired.Namespace || len(actual.OwnerReferences) != 0 || actual.Spec.StorageClassName == nil || desired.Spec.StorageClassName == nil || *actual.Spec.StorageClassName != *desired.Spec.StorageClassName || len(actual.Spec.AccessModes) != 1 || actual.Spec.AccessModes[0] != corev1.ReadWriteOnce || actual.Spec.VolumeMode != nil && *actual.Spec.VolumeMode != corev1.PersistentVolumeFilesystem {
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
	return q.Cmp(resource.MustParse("1Gi")) == 0 && actual.Spec.DataSource == nil && actual.Spec.DataSourceRef == nil
}
func (p *Provider) current(ctx context.Context, params machinery.PopulatorParams) (*corev1.PersistentVolumeClaim, *corev1.PersistentVolumeClaim, error) {
	if params.Pvc == nil || params.PvcPrime == nil || params.Pvc.Namespace == p.Store.Namespace || params.PvcPrime.Namespace != p.Store.Namespace {
		return nil, nil, state.ErrRecovery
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
		return nil, nil, state.ErrRecovery
	}
	return claim, prime, nil
}

// Complete accepts only the recorded UID and invocation, then durably saves success evidence.
func (p *Provider) Complete(ctx context.Context, params machinery.PopulatorParams) (bool, error) {
	if params.Pvc == nil {
		return false, state.ErrRecovery
	}
	defer p.lockRequest(identity(params.Pvc))()
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		return false, safe(err)
	}
	if r.Phase == "failed" {
		return false, errors.New(r.Reason)
	}
	if r.Result != nil {
		return true, nil
	}
	if r.Attempt == nil || r.Attempt.Worker == nil || r.Input == nil {
		return false, state.ErrRecovery
	}
	pod, err := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
	if err != nil {
		return false, safe(err)
	}
	if identity(pod) != *r.Attempt.Worker || !worker.Matches(pod, worker.Pod(r, p.WorkerImage, p.WorkerServiceAccount)) {
		return false, state.ErrRecovery
	}
	if pod.DeletionTimestamp != nil {
		return false, state.ErrRecovery
	}
	var termination *corev1.ContainerStateTerminated
	for _, status := range pod.Status.ContainerStatuses {
		if status.Name == worker.ContainerName {
			termination = status.State.Terminated
		}
	}
	if termination == nil && pod.Status.Phase != corev1.PodFailed && pod.Status.Phase != corev1.PodSucceeded {
		return false, nil
	}
	// Container termination and aggregate Pod phase can arrive in separate status updates.
	// A valid zero-exit outcome while phase is still nonterminal is not a failed attempt.
	if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
		return false, nil
	}
	outcome, decodeErr := protocol.Outcome{}, protocol.ErrInvalid
	if termination != nil {
		outcome, decodeErr = protocol.Decode([]byte(termination.Message))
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
		r.Fail(reason)
		if decodeErr == nil && outcome.Outcome == "failed" {
			r.Failure.Category = outcome.Category
		}
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return false, safe(err)
		}
		_ = p.project(ctx, r)
		return false, errors.New(reason)
	}
	_, prime, err := p.current(ctx, params)
	if err != nil {
		return false, safe(err)
	}
	if string(prime.UID) != r.Prime.UID || prime.Annotations[state.Prefix+"request-record-uid"] != string(cm.UID) || prime.Spec.VolumeName == "" {
		return false, state.ErrRecovery
	}
	pv, err := p.Client.CoreV1().PersistentVolumes().Get(ctx, prime.Spec.VolumeName, metav1.GetOptions{})
	if err != nil {
		return false, safe(err)
	}
	if pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != prime.UID || pv.Spec.ClaimRef.Name != prime.Name || pv.Spec.ClaimRef.Namespace != prime.Namespace {
		return false, state.ErrRecovery
	}
	r.Prime.PV = &state.PVIdentity{Name: pv.Name, UID: string(pv.UID)}
	r.Result = &state.Result{AttemptSequence: r.Attempt.Sequence, WorkerUID: r.Attempt.Worker.UID, SourceUID: r.Input.Source.UID, ResolvedDigest: r.Input.ResolvedDigest, PrimeUID: r.Prime.UID, PV: *r.Prime.PV, Verified: true, Outcome: "succeeded", Stage: "verifying", Category: "Success", ObservedAt: time.Now().UTC().Format(time.RFC3339)}
	r.Attempt.State = "verified"
	r.Stage = "binding"
	r.Reason = "Binding"
	if _, err = p.Store.Save(ctx, cm, r); err != nil {
		return false, safe(err)
	}
	if err = p.project(ctx, r); err != nil {
		return false, err
	}
	return true, nil
}

func (p *Provider) project(ctx context.Context, r state.Record) error {
	claim, err := p.Client.CoreV1().PersistentVolumeClaims(r.Request.Namespace).Get(ctx, r.Request.Name, metav1.GetOptions{})
	if err != nil {
		return safe(err)
	}
	if string(claim.UID) != r.Request.UID {
		return state.ErrRecovery
	}
	copy := claim.DeepCopy()
	if copy.Annotations == nil {
		copy.Annotations = map[string]string{}
	}
	fields := map[string]string{"phase": r.Phase, "stage": r.Stage, "reason": r.Reason, "retryable": "false", "cleanup": "pending"}
	if r.Cleanup.Worker == "complete" && r.Cleanup.Scratch == "complete" && (r.Cleanup.Credentials == "complete" || r.Cleanup.Credentials == "not-created") && r.Cleanup.Prime == "complete" && r.Cleanup.Finalizer == "complete" {
		fields["cleanup"] = "complete"
	}
	if r.Cleanup.Prime == "retained" || r.Cleanup.Finalizer == "retained" {
		fields["cleanup"] = "manual-intervention"
	}
	if r.Attempt != nil {
		fields["attempt-number"] = strconv.Itoa(r.Attempt.Ordinal)
		if r.Attempt.Worker != nil {
			fields["attempt"] = r.Attempt.Worker.UID
		}
	}
	changed := false
	for k, v := range fields {
		if copy.Annotations[state.Prefix+k] != v {
			copy.Annotations[state.Prefix+k] = v
			changed = true
		}
	}
	for _, k := range []string{"attempt", "attempt-number", "next-retry-at"} {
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
	if claim.Annotations[state.Prefix+"phase"] != r.Phase || claim.Annotations[state.Prefix+"reason"] != r.Reason {
		now := metav1.Now()
		eventType := corev1.EventTypeNormal
		if r.Phase == "failed" {
			eventType = corev1.EventTypeWarning
		}
		_, err = p.Client.CoreV1().Events(copy.Namespace).Create(ctx, &corev1.Event{ObjectMeta: metav1.ObjectMeta{GenerateName: "bootc-", Namespace: copy.Namespace}, InvolvedObject: corev1.ObjectReference{APIVersion: "v1", Kind: "PersistentVolumeClaim", Namespace: copy.Namespace, Name: copy.Name, UID: copy.UID}, Reason: r.Reason, Message: "Simulated fixture population: " + r.Reason, Type: eventType, Source: corev1.EventSource{Component: "bootc-volume-populator"}, FirstTimestamp: now, LastTimestamp: now, Count: 1}, metav1.CreateOptions{})
	}
	return safe(err)
}

// Cleanup deletes only identity-checked provider resources and reports pending deletion.
func (p *Provider) Cleanup(ctx context.Context, params machinery.PopulatorParams) error {
	if params.Pvc == nil {
		return state.ErrRecovery
	}
	defer p.lockRequest(identity(params.Pvc))()
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		return safe(err)
	}
	return p.cleanup(ctx, cm, r)
}
func (p *Provider) cleanup(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if r.Attempt == nil || (r.Cleanup.Worker == "complete" && r.Cleanup.Scratch == "complete" && (r.Cleanup.Credentials == "complete" || r.Cleanup.Credentials == "not-created")) {
		return nil
	}
	var err error
	cm, r, err = p.recoverResources(ctx, cm, r)
	if err != nil {
		return safe(err)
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
			if identity(pod) != *id || !worker.Matches(pod, worker.Pod(r, p.WorkerImage, p.WorkerServiceAccount)) {
				return state.ErrRecovery
			}
			uid := types.UID(id.UID)
			rv := pod.ResourceVersion
			if err := p.Client.CoreV1().Pods(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); err != nil && !apierrors.IsNotFound(err) {
				return safe(err)
			}
			pending = true
		}
	}
	if !pending && r.Attempt.CredentialCopy != nil && r.Cleanup.Credentials != "complete" {
		id := r.Attempt.CredentialCopy
		secret, e := p.Client.CoreV1().Secrets(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if apierrors.IsNotFound(e) {
			r.Cleanup.Credentials = "complete"
		} else if e != nil {
			return safe(e)
		} else {
			if identity(secret) != *id || !p.copyMatches(secret, r) {
				return state.ErrRecovery
			}
			uid := types.UID(id.UID)
			rv := secret.ResourceVersion
			if e = p.Client.CoreV1().Secrets(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); e != nil && !apierrors.IsNotFound(e) {
				return safe(e)
			}
			pending = true
		}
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
				return state.ErrRecovery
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
		return errors.New("CleanupPending")
	}
	return nil
}

func (p *Provider) lockRequest(request state.Identity) func() {
	return p.locks.lock(state.Name("request", p.Store.InstallationID, request.Namespace, request.UID, 0))
}
