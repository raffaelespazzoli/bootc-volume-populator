package provider

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/uuid"
)

func (p *Provider) resetOutput(ctx context.Context, cm *corev1.ConfigMap, r state.Record, claim, prime *corev1.PersistentVolumeClaim) (bool, error) {
	previous := r.Retry.OutputOwner
	if previous == nil || previous.Attempt.Worker == nil {
		return true, nil
	}
	if r.Result != nil || r.Attempt.Worker != nil || r.Attempt.State != "reserved" || identity(prime) != r.Prime.Identity || prime.Annotations[state.Prefix+"request-record-uid"] != string(cm.UID) || claim.Spec.VolumeName != "" || claim.Status.Phase == corev1.ClaimBound || prime.Spec.VolumeName == "" {
		return false, p.resetRecovery(ctx, cm, r)
	}
	pv, e := p.Client.CoreV1().PersistentVolumes().Get(ctx, prime.Spec.VolumeName, metav1.GetOptions{})
	if e != nil || pv.UID == "" || pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != prime.UID || pv.Spec.ClaimRef.Name != prime.Name || pv.Spec.ClaimRef.Namespace != prime.Namespace {
		return false, p.resetRecovery(ctx, cm, r)
	}
	pvID := state.PVIdentity{Name: pv.Name, UID: string(pv.UID)}
	if r.Prime.PV != nil && *r.Prime.PV != pvID {
		return false, p.resetRecovery(ctx, cm, r)
	}
	r.Prime.PV = &pvID
	if r.Retry.Reset == nil {
		mode := "Filesystem"
		if prime.Spec.VolumeMode != nil {
			mode = string(*prime.Spec.VolumeMode)
		}
		r.Retry.Reset = &state.ResetRuntime{Version: 1, InvocationID: string(uuid.NewUUID()), PriorSequence: previous.Attempt.Sequence, PV: pvID, Mode: mode, CreateRequestedAt: p.now().UTC().Format(time.RFC3339)}
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return false, safe(e)
		}
		cm, r, e = p.Store.Load(ctx, r.Request)
		if e != nil {
			return false, safe(e)
		}
	}
	z := r.Retry.Reset
	if z.PV != pvID {
		return false, p.resetRecovery(ctx, cm, r)
	}
	if z.RecoveryRequired {
		return false, p.resetRecovery(ctx, cm, r)
	}
	if z.Removed {
		if z.CompletedAt == "" {
			return false, p.resetRecovery(ctx, cm, r)
		}
		return true, nil
	}
	desired := worker.ResetPod(r)
	pod, e := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		if z.Pod != nil {
			if z.CompletedAt == "" {
				return false, p.resetRecovery(ctx, cm, r)
			}
			z.Removed = true
			_, e = p.Store.Save(ctx, cm, r)
			return e == nil, safe(e)
		}
		if e = p.resetExclusive(ctx, r, nil); e != nil {
			return false, e
		}
		pod, e = p.Client.CoreV1().Pods(r.Prime.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	}
	if e != nil {
		return false, safe(e)
	}
	if pod.UID == "" || !resetMatches(pod, desired) || z.Pod != nil && identity(pod) != *z.Pod {
		return false, p.resetRecovery(ctx, cm, r)
	}
	if z.Pod == nil {
		if !hasWriterFinalizer(pod) {
			return false, p.resetRecovery(ctx, cm, r)
		}
		id := identity(pod)
		z.Pod = &id
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return false, safe(e)
		}
		cm, r, e = p.Store.Load(ctx, r.Request)
		if e != nil {
			return false, safe(e)
		}
		z = r.Retry.Reset
	}
	if e = p.resetExclusive(ctx, r, pod); e != nil {
		return false, e
	}
	if z.CompletedAt == "" {
		if !hasWriterFinalizer(pod) {
			return false, p.resetRecovery(ctx, cm, r)
		}
		if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
			return false, nil
		}
		if len(pod.Status.ContainerStatuses) != 1 || pod.Status.ContainerStatuses[0].Name != "reset" || pod.Status.ContainerStatuses[0].State.Terminated == nil {
			return false, p.resetRecovery(ctx, cm, r)
		}
		term := pod.Status.ContainerStatuses[0].State.Terminated
		if z.StoppedAt == "" {
			z.StoppedAt = p.now().UTC().Format(time.RFC3339Nano)
			code := term.ExitCode
			z.ExitCode = &code
		}
		var shape map[string]json.RawMessage
		var result struct {
			Version    int    `json:"version"`
			Invocation string `json:"invocation"`
		}
		if pod.Status.Phase != corev1.PodSucceeded || term.ExitCode != 0 || protocol.ValidateJSON([]byte(term.Message), 2048) != nil || json.Unmarshal([]byte(term.Message), &shape) != nil || len(shape) != 2 || shape["version"] == nil || shape["invocation"] == nil || json.Unmarshal([]byte(term.Message), &result) != nil || result.Version != 1 || result.Invocation != z.InvocationID {
			return false, p.resetRecovery(ctx, cm, r)
		}
		z.CompletedAt = p.now().UTC().Format(time.RFC3339)
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return false, safe(e)
		}
	}
	if hasWriterFinalizer(pod) {
		copy := pod.DeepCopy()
		copy.Finalizers = nil
		for _, f := range pod.Finalizers {
			if f != worker.WriterFinalizer {
				copy.Finalizers = append(copy.Finalizers, f)
			}
		}
		pod, e = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
		if e != nil {
			return false, safe(e)
		}
	}
	uid, rv := pod.UID, pod.ResourceVersion
	e = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}})
	if e != nil && !apierrors.IsNotFound(e) {
		return false, safe(e)
	}
	return false, errors.New("CleanupPending")
}

// resetExclusive checks active readers as well as writers on the output prime.
func (p *Provider) resetExclusive(ctx context.Context, r state.Record, allowed *corev1.Pod) error {
	pods, e := p.Client.CoreV1().Pods(r.Prime.Namespace).List(ctx, metav1.ListOptions{})
	if e != nil {
		return safe(e)
	}
	for _, pod := range pods.Items {
		if allowed != nil && identity(&pod) == identity(allowed) {
			continue
		}
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		for _, v := range pod.Spec.Volumes {
			if v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName == r.Prime.Name {
				return state.ErrRecovery
			}
		}
	}
	if p.VMClient == nil {
		return nil
	}
	available, e := p.applianceVMIAvailable()
	if e != nil {
		return safe(e)
	}
	if !available {
		return nil
	}
	vmis, e := p.VMClient.Resource(worker.VMIResource).Namespace(r.Prime.Namespace).List(ctx, metav1.ListOptions{})
	if e != nil {
		return safe(e)
	}
	for _, vmi := range vmis.Items {
		phase, _, _ := unstructured.NestedString(vmi.Object, "status", "phase")
		if phase == "Succeeded" || phase == "Failed" {
			continue
		}
		volumes, _, e := unstructured.NestedSlice(vmi.Object, "spec", "volumes")
		if e != nil {
			return state.ErrRecovery
		}
		for _, v := range volumes {
			m, ok := v.(map[string]any)
			if !ok {
				return state.ErrRecovery
			}
			name, _, _ := unstructured.NestedString(m, "persistentVolumeClaim", "claimName")
			if name == r.Prime.Name {
				return state.ErrRecovery
			}
		}
	}
	return nil
}

func resetMatches(actual, desired *corev1.Pod) bool {
	if desired.Annotations["openshift.io/required-scc"] == "restricted-v2" {
		return applianceVerifierMatches(actual, desired)
	}
	return applianceExecutableShape(actual) && worker.ResetMatches(actual, desired)
}

// persistResetRecovery records a bounded diagnosis without changing ambiguous identity.
func (p *Provider) persistResetRecovery(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, error) {
	if r.Retry == nil || r.Retry.Reset == nil {
		return cm, r, state.ErrRecovery
	}
	r.Retry.Reset.RecoveryRequired = true
	r.FailAt("StateRecoveryRequired", p.now())
	if _, err := p.Store.Save(ctx, cm, r); err != nil {
		return cm, r, safe(err)
	}
	next, stored, err := p.Store.Load(ctx, r.Request)
	if err != nil {
		return cm, r, safe(err)
	}
	if stored.Result == nil {
		projection := stored
		projection.Phase = "failed"
		projection.Reason = "StateRecoveryRequired"
		_ = p.project(ctx, projection)
	}
	return next, stored, nil
}
func (p *Provider) resetRecovery(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	_, _, err := p.persistResetRecovery(ctx, cm, r)
	if err != nil {
		return err
	}
	return state.ErrRecovery
}

// cleanupReset stops only the exact owned reset, retains evidence until terminal,
// and requires observed absence before runtime cleanup can report success.
func (p *Provider) cleanupReset(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, error) {
	var err error
	cm, r, err = p.persistResetRecovery(ctx, cm, r)
	if err != nil {
		return cm, r, err
	}
	z := r.Retry.Reset
	desired := worker.ResetPod(r)
	pod, err := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		if z.Pod == nil || z.StoppedAt == "" {
			return cm, r, state.ErrRecovery
		}
		z.Removed = true
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, safe(err)
		}
		return p.Store.Load(ctx, r.Request)
	}
	if err != nil {
		return cm, r, safe(err)
	}
	if pod.UID == "" || !resetMatches(pod, desired) || z.Pod != nil && identity(pod) != *z.Pod {
		return cm, r, state.ErrRecovery
	}
	if z.Pod == nil {
		if !hasWriterFinalizer(pod) {
			return cm, r, state.ErrRecovery
		}
		id := identity(pod)
		z.Pod = &id
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, safe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return cm, r, safe(err)
		}
		z = r.Retry.Reset
	}
	if z.StoppedAt == "" {
		if !hasWriterFinalizer(pod) {
			return cm, r, state.ErrRecovery
		}
		terminal := pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
		if !terminal {
			if pod.DeletionTimestamp == nil {
				uid, rv := pod.UID, pod.ResourceVersion
				if err = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); err != nil {
					return cm, r, safe(err)
				}
			}
			return cm, r, errors.New("CleanupPending")
		}
		if len(pod.Status.ContainerStatuses) != 1 || pod.Status.ContainerStatuses[0].Name != "reset" || pod.Status.ContainerStatuses[0].State.Terminated == nil {
			return cm, r, state.ErrRecovery
		}
		z.StoppedAt = p.now().UTC().Format(time.RFC3339Nano)
		code := pod.Status.ContainerStatuses[0].State.Terminated.ExitCode
		z.ExitCode = &code
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, safe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return cm, r, safe(err)
		}
	}
	if hasWriterFinalizer(pod) {
		copy := pod.DeepCopy()
		copy.Finalizers = nil
		for _, f := range pod.Finalizers {
			if f != worker.WriterFinalizer {
				copy.Finalizers = append(copy.Finalizers, f)
			}
		}
		pod, err = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
		if err != nil {
			return cm, r, safe(err)
		}
	}
	uid, rv := pod.UID, pod.ResourceVersion
	if err = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); err != nil && !apierrors.IsNotFound(err) {
		return cm, r, safe(err)
	}
	return cm, r, errors.New("CleanupPending")
}
