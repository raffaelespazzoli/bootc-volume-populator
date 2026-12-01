package provider

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (p *Provider) completeAppliance(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (bool, error) {
	if r.Result != nil {
		return true, nil
	}
	if expired, err := p.expireAppliance(ctx, cm, r); expired || err != nil {
		return false, err
	}
	if err := p.checkMeasuredStorage(ctx, r); err != nil {
		return false, err
	}
	if err := p.checkApplianceInputs(ctx, r); err != nil {
		return false, err
	}
	var stopped bool
	var err error
	cm, r, stopped, err = p.observeAppliance(ctx, cm, r)
	if err != nil {
		return false, err
	}
	if !stopped {
		return false, p.observeActiveDiagnostic(ctx, cm, r)
	}
	writer, err := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
	if err != nil {
		return false, vmSafe(err)
	}
	if identity(writer) != *r.Attempt.Worker || len(writer.Status.ContainerStatuses) != 1 || writer.Status.ContainerStatuses[0].Name != "appliance" || writer.Status.ContainerStatuses[0].State.Terminated == nil {
		return false, state.ErrRecovery
	}
	// Cessation permits safe reading/cleanup, but a failed launcher (deadline,
	// cancellation, OOM or lost helper) cannot authorize a successful handoff,
	// even if the guest managed to persist a success slot just before it failed.
	if writer.Status.Phase != corev1.PodSucceeded || writer.Status.ContainerStatuses[0].State.Terminated.ExitCode != 0 {
		r.FailAt("ConversionFailed", p.now())
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return false, vmSafe(err)
		}
		return false, p.project(ctx, r)
	}
	if err = p.applianceVolumesExclusive(ctx, r, false); err != nil {
		return false, err
	}
	desired := worker.ApplianceVerifier(r)
	pod, e := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		if r.Attempt.Appliance.Verifier != nil {
			return false, state.ErrRecovery
		}
		pod, e = p.Client.CoreV1().Pods(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	}
	if e != nil {
		return false, vmSafe(e)
	}
	if !appliancePlacementMatches(r, pod.Spec.NodeName) || !applianceVerifierMatches(pod, desired) || r.Attempt.Appliance.Verifier != nil && identity(pod) != *r.Attempt.Appliance.Verifier {
		return false, state.ErrRecovery
	}
	if r.Attempt.Appliance.Verifier == nil {
		id := identity(pod)
		r.Attempt.Appliance.Verifier = &id
		r.Stage = "verifying"
		r.Reason = "Verifying"
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return false, vmSafe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return false, vmSafe(err)
		}
	}
	if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
		return false, p.project(ctx, r)
	}
	var result protocol.ApplianceResult
	valid := false
	var exit int32 = -1
	for _, c := range pod.Status.ContainerStatuses {
		if c.Name == "verifier" && c.State.Terminated != nil {
			result, err = protocol.DecodeApplianceResult([]byte(c.State.Terminated.Message))
			exit = c.State.Terminated.ExitCode
			valid = err == nil && result.Matches(r.ApplianceExpectation())
		}
	}
	if !valid || exit != 0 || result.Outcome != "succeeded" || result.ConverterExitCode != 0 || !result.SizeMatches(r.ApplianceExpectation()) || pod.Status.Phase != corev1.PodSucceeded {
		reason := "ResultInvalid"
		if valid && result.Outcome == "failed" {
			r.Stage = result.Stage
			reason = result.Category
			if reason == "InternalError" {
				reason = "StateRecoveryRequired"
			}
		}
		if valid && result.SchemaVersion == 4 && result.Outcome == "failed" && result.Category == "InsufficientCapacity" && result.ConverterExitCode != 0 && result.Bytes == 0 && result.PlannedBytes >= 1048576 && result.OutputBytes > 0 && result.PlannedBytes > min(r.ApplianceExpectation().RequestedBytes, result.OutputBytes) {
			r.Attempt.Appliance.CapacityResult = &result
		}
		r.FailAt(reason, p.now())
		if valid && result.Outcome == "failed" {
			r.Failure.Category = result.Category
		}
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return false, vmSafe(err)
		}
		_ = p.project(ctx, r)
		return false, errors.New(reason)
	}
	prime, e := p.Client.CoreV1().PersistentVolumeClaims(p.Store.Namespace).Get(ctx, r.Prime.Name, metav1.GetOptions{})
	if e != nil {
		return false, vmSafe(e)
	}
	if identity(prime) != r.Prime.Identity || prime.Annotations[state.Prefix+"request-record-uid"] != string(cm.UID) || prime.Spec.VolumeName == "" || prime.DeletionTimestamp != nil {
		return false, state.ErrRecovery
	}
	pv, e := p.Client.CoreV1().PersistentVolumes().Get(ctx, prime.Spec.VolumeName, metav1.GetOptions{})
	if e != nil {
		return false, vmSafe(e)
	}
	if pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != prime.UID || pv.Spec.ClaimRef.Namespace != prime.Namespace || pv.Spec.ClaimRef.Name != prime.Name {
		return false, state.ErrRecovery
	}
	v := r.Attempt.Appliance
	r.Prime.PV = &state.PVIdentity{Name: pv.Name, UID: string(pv.UID)}
	r.Result = &state.Result{AttemptSequence: r.Attempt.Sequence, WorkerUID: r.Attempt.Worker.UID, SourceUID: r.Input.Source.UID, ResolvedDigest: r.Input.ResolvedDigest, PrimeUID: r.Prime.UID, PV: *r.Prime.PV, Verified: true, Outcome: "succeeded", Stage: "verifying", Category: "Success", ObservedAt: time.Now().UTC().Format(time.RFC3339), Appliance: &state.ApplianceVerification{PlannedBytes: result.PlannedBytes, OutputBytes: result.OutputBytes, InvocationID: v.InvocationID, RuntimeSHA256: v.Invocation.RuntimeSHA256, Verifier: *v.Verifier, ScratchUID: r.Attempt.Scratch.UID, Bytes: result.Bytes, SHA256: result.SHA256, WritersStoppedAt: v.WritersStoppedAt}}
	r.Attempt.State = "verified"
	r.Stage = "binding"
	r.Reason = "Binding"
	if _, err = p.Store.Save(ctx, cm, r); err != nil {
		return false, vmSafe(err)
	}
	return true, p.project(ctx, r)
}

func placementMatches(r state.Record, node string) bool {
	if r.Attempt == nil || r.Attempt.VM == nil || r.Attempt.VM.Invocation.Storage == nil || r.Attempt.VM.Invocation.Storage.Profile == nil {
		return true
	}
	selected := r.Attempt.VM.Invocation.Storage.Profile.SelectedNode
	return selected == "" || node == "" || node == selected
}

func appliancePlacementMatches(r state.Record, node string) bool {
	p := r.StorageAdmission().Profile
	return node == "" || p.SelectedNode == "" || node == p.SelectedNode
}

func applianceMatches(actual, desired *corev1.Pod) bool {
	if !applianceExecutableShape(actual) || len(desired.Spec.Containers) != 1 {
		return false
	}
	if !reflect.DeepEqual(actual.Spec.Containers[0].Env, desired.Spec.Containers[0].Env) || !reflect.DeepEqual(actual.Spec.TerminationGracePeriodSeconds, desired.Spec.TerminationGracePeriodSeconds) {
		return false
	}
	if !apiequality.Semantic.DeepEqual(actual.Spec.Containers[0].Resources, desired.Spec.Containers[0].Resources) || !apiequality.Semantic.DeepEqual(actual.Spec.Volumes, desired.Spec.Volumes) {
		return false
	}
	a, b := actual.DeepCopy(), desired.DeepCopy()
	a.Spec.Containers[0].Resources = b.Spec.Containers[0].Resources
	a.Spec.Volumes = b.Spec.Volumes
	a.Spec.Containers[0].Env = nil
	b.Spec.Containers[0].Env = nil
	return verifierMatches(a, b)
}

func (p *Provider) ensureAppliance(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if expired, e := p.expireAppliance(ctx, cm, r); expired || e != nil {
		return e
	}
	if err := p.applianceVolumesExclusive(ctx, r, true); err != nil {
		return err
	}
	desired, err := worker.ApplianceConfig(r)
	if err != nil {
		return err
	}
	config, e := p.Client.CoreV1().ConfigMaps(r.Prime.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		if r.Attempt.Appliance.ConfigMap != nil {
			return state.ErrRecovery
		}
		config, e = p.Client.CoreV1().ConfigMaps(r.Prime.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	}
	if e != nil {
		return vmSafe(e)
	}
	id := identity(config)
	if id.UID == "" || !worker.ApplianceConfigMatches(config, desired) || r.Attempt.Appliance.ConfigMap != nil && id != *r.Attempt.Appliance.ConfigMap {
		return state.ErrRecovery
	}
	if r.Attempt.Appliance.ConfigMap == nil {
		r.Attempt.Appliance.ConfigMap = &id
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return vmSafe(e)
		}
		cm, r, e = p.Store.Load(ctx, r.Request)
		if e != nil {
			return vmSafe(e)
		}
	}
	if r.Attempt.Appliance.CreateRequestedAt == "" {
		r.Attempt.Appliance.CreateRequestedAt = time.Now().UTC().Format(time.RFC3339)
		r.Cleanup.Worker = "pending"
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return vmSafe(e)
		}
		cm, r, e = p.Store.Load(ctx, r.Request)
		if e != nil {
			return vmSafe(e)
		}
	}
	wanted, e := worker.AppliancePod(r)
	if e != nil {
		return e
	}
	pod, e := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, wanted.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		if r.Attempt.Worker != nil {
			return state.ErrRecovery
		}
		pod, e = p.Client.CoreV1().Pods(r.Prime.Namespace).Create(ctx, wanted, metav1.CreateOptions{})
	}
	if e != nil {
		return vmSafe(e)
	}
	// The library calls Populate before Complete. An already-bound deleting
	// writer must reach Complete to persist its exact terminal cessation/failure.
	// Deletion never authorizes adoption; UID/spec/finalizer checks still apply.
	if len(pod.Spec.Containers) != 1 || !applianceMatches(pod, wanted) || !appliancePlacementMatches(r, pod.Spec.NodeName) || !hasWriterFinalizer(pod) || pod.DeletionTimestamp != nil && r.Attempt.Worker == nil {
		return state.ErrRecovery
	}
	id = identity(pod)
	if id.UID == "" || r.Attempt.Worker != nil && id != *r.Attempt.Worker {
		return state.ErrRecovery
	}
	if r.Attempt.Worker == nil {
		r.Attempt.Worker = &id
		r.Attempt.State = "running"
		r.Stage, r.Reason = podDiagnostic(pod)
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return vmSafe(e)
		}
	}
	return p.project(ctx, r)
}

func hasWriterFinalizer(pod *corev1.Pod) bool {
	for _, f := range pod.Finalizers {
		if f == worker.WriterFinalizer {
			return true
		}
	}
	return false
}

func (p *Provider) observeAppliance(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, bool, error) {
	if r.Attempt == nil || r.Attempt.Appliance == nil || r.Attempt.Worker == nil {
		return cm, r, false, state.ErrRecovery
	}
	wanted, e := worker.AppliancePod(r)
	if e != nil {
		return cm, r, false, e
	}
	pod, e := p.Client.CoreV1().Pods(r.Prime.Namespace).Get(ctx, wanted.Name, metav1.GetOptions{})
	if e != nil {
		return cm, r, false, vmSafe(e)
	}
	if identity(pod) != *r.Attempt.Worker || len(pod.Spec.Containers) != 1 || !applianceMatches(pod, wanted) || !appliancePlacementMatches(r, pod.Spec.NodeName) {
		return cm, r, false, state.ErrRecovery
	}
	terminal := pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
	if !terminal || len(pod.Status.ContainerStatuses) != 1 || pod.Status.ContainerStatuses[0].Name != "appliance" || pod.Status.ContainerStatuses[0].State.Terminated == nil {
		return cm, r, false, nil
	}
	// Terminal kubelet status, not an exit-code success claim, proves cessation.
	if r.Attempt.Appliance.WritersStoppedAt == "" {
		if !hasWriterFinalizer(pod) {
			return cm, r, false, state.ErrRecovery
		}
		r.Attempt.Appliance.WritersStoppedAt = time.Now().UTC().Format(time.RFC3339)
		if _, e = p.Store.Save(ctx, cm, r); e != nil {
			return cm, r, false, vmSafe(e)
		}
		cm, r, e = p.Store.Load(ctx, r.Request)
		if e != nil {
			return cm, r, false, vmSafe(e)
		}
	}
	return cm, r, true, nil
}

func (p *Provider) expireAppliance(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (bool, error) {
	if r.Attempt == nil || r.Attempt.Appliance == nil || r.Result != nil || r.Phase == "failed" {
		return false, nil
	}
	a := r.Attempt.Appliance
	if a.CreateRequestedAt == "" {
		return false, nil
	}
	start, seconds, reason := a.CreateRequestedAt, a.Invocation.DeadlineSeconds+180, "ConversionFailed"
	if a.WritersStoppedAt != "" {
		start = a.WritersStoppedAt
		seconds = 1020
		reason = "OutputVerificationFailed"
	}
	t, e := time.Parse(time.RFC3339, start)
	if e != nil {
		return false, state.ErrRecovery
	}
	if time.Now().Before(t.Add(time.Duration(seconds) * time.Second)) {
		return false, nil
	}
	r.FailAt(reason, p.now())
	if _, e = p.Store.Save(ctx, cm, r); e != nil {
		return true, vmSafe(e)
	}
	cm, r, e = p.Store.Load(ctx, r.Request)
	if e != nil {
		return true, vmSafe(e)
	}
	return true, p.cleanupAppliance(ctx, cm, r)
}

// applianceVolumesExclusive checks the protected namespace before handing storage
// to another executor. Namespace admission remains the protection against races.
func (p *Provider) applianceVolumesExclusive(ctx context.Context, r state.Record, allowWriter bool) error {
	pods, e := p.Client.CoreV1().Pods(r.Prime.Namespace).List(ctx, metav1.ListOptions{})
	if e != nil {
		return vmSafe(e)
	}
	desiredReader := worker.ApplianceVerifier(r)
	for _, pod := range pods.Items {
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		uses := false
		for _, v := range pod.Spec.Volumes {
			if v.PersistentVolumeClaim != nil && (v.PersistentVolumeClaim.ClaimName == r.Prime.Name || v.PersistentVolumeClaim.ClaimName == r.Attempt.Scratch.Name) {
				uses = true
			}
		}
		if !uses {
			continue
		}
		if allowWriter && r.Attempt.Appliance.ConfigMap != nil {
			desired, e := worker.AppliancePod(r)
			if e == nil && applianceMatches(&pod, desired) && hasWriterFinalizer(&pod) && (r.Attempt.Worker == nil || identity(&pod) == *r.Attempt.Worker) {
				continue
			}
		}
		if !allowWriter && applianceVerifierMatches(&pod, desiredReader) && (r.Attempt.Appliance.Verifier == nil || identity(&pod) == *r.Attempt.Appliance.Verifier) {
			continue
		}
		return state.ErrRecovery
	}
	return nil
}

// Restrict every additional execution surface in the new runtime. Legacy
// matchers remain unchanged so retained admission semantics are not redefined.
func applianceExecutableShape(pod *corev1.Pod) bool {
	s := pod.Spec
	if len(s.Containers) != 1 || s.ShareProcessNamespace != nil && *s.ShareProcessNamespace || s.HostUsers != nil || s.RuntimeClassName != nil || len(s.ResourceClaims) != 0 || len(s.Overhead) != 0 || s.DNSConfig != nil || len(s.HostAliases) != 0 || s.Hostname != "" || s.Subdomain != "" || s.DNSPolicy != "" && s.DNSPolicy != corev1.DNSClusterFirst || s.SchedulerName != "" && s.SchedulerName != "default-scheduler" {
		return false
	}
	c := s.Containers[0]
	return c.Lifecycle == nil && c.LivenessProbe == nil && c.ReadinessProbe == nil && c.StartupProbe == nil && c.WorkingDir == "" && !c.Stdin && !c.StdinOnce && !c.TTY && len(c.Ports) == 0 && len(c.ResizePolicy) == 0 && len(c.RestartPolicyRules) == 0 && (c.ImagePullPolicy == "" || c.ImagePullPolicy == corev1.PullIfNotPresent)
}

func verifierMatches(actual, desired *corev1.Pod) bool {
	if !reflect.DeepEqual(actual.Spec.Affinity, desired.Spec.Affinity) || !reflect.DeepEqual(actual.Spec.NodeSelector, desired.Spec.NodeSelector) || !reflect.DeepEqual(actual.Spec.ActiveDeadlineSeconds, desired.Spec.ActiveDeadlineSeconds) || actual.Annotations["openshift.io/scc"] != "restricted-v2" || actual.Name != desired.Name || actual.Namespace != desired.Namespace || len(actual.OwnerReferences) > 0 || actual.Spec.HostNetwork || actual.Spec.HostPID || actual.Spec.HostIPC || actual.Spec.AutomountServiceAccountToken == nil || *actual.Spec.AutomountServiceAccountToken || actual.Spec.RestartPolicy != corev1.RestartPolicyNever || actual.Spec.ServiceAccountName != desired.Spec.ServiceAccountName || len(actual.Spec.InitContainers) > 0 || len(actual.Spec.EphemeralContainers) > 0 || len(actual.Spec.Containers) != 1 || !reflect.DeepEqual(actual.Spec.Volumes, desired.Spec.Volumes) {
		return false
	}
	a, b := actual.Spec.Containers[0], desired.Spec.Containers[0]
	if a.SecurityContext == nil || a.SecurityContext.RunAsUser == nil || *a.SecurityContext.RunAsUser <= 0 || a.SecurityContext.RunAsGroup != nil && *a.SecurityContext.RunAsGroup <= 0 {
		return false
	}
	admitted := a.SecurityContext.DeepCopy()
	admitted.RunAsUser = nil
	admitted.RunAsGroup = nil
	if !reflect.DeepEqual(admitted, b.SecurityContext) {
		return false
	}
	if a.Name != b.Name || a.Image != b.Image || !reflect.DeepEqual(a.Args, b.Args) || !reflect.DeepEqual(a.Resources, b.Resources) || len(a.Command) > 0 || len(a.Env) > 0 || len(a.EnvFrom) > 0 || !reflect.DeepEqual(a.VolumeMounts, b.VolumeMounts) || !reflect.DeepEqual(a.VolumeDevices, b.VolumeDevices) || a.RestartPolicy != nil || a.TerminationMessagePath != b.TerminationMessagePath || a.TerminationMessagePolicy != b.TerminationMessagePolicy {
		return false
	}
	sc := actual.Spec.SecurityContext
	if sc == nil || sc.RunAsNonRoot == nil || !*sc.RunAsNonRoot || sc.RunAsUser != nil && *sc.RunAsUser <= 0 || sc.RunAsGroup != nil && *sc.RunAsGroup <= 0 || sc.FSGroup != nil && *sc.FSGroup <= 0 || sc.SeccompProfile == nil || sc.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault || len(sc.Sysctls) > 0 {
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
	return true
}

func applianceVerifierMatches(actual, expected *corev1.Pod) bool {
	return applianceExecutableShape(actual) && verifierMatches(actual, expected)
}

func (p *Provider) checkApplianceInputs(ctx context.Context, r state.Record) error {
	a := r.Attempt.Appliance
	if a.ConfigMap == nil {
		return state.ErrRecovery
	}
	expected, e := worker.ApplianceConfig(r)
	if e != nil {
		return e
	}
	actual, e := p.Client.CoreV1().ConfigMaps(a.ConfigMap.Namespace).Get(ctx, a.ConfigMap.Name, metav1.GetOptions{})
	if e != nil {
		return vmSafe(e)
	}
	if identity(actual) != *a.ConfigMap || actual.DeletionTimestamp != nil || !worker.ApplianceConfigMatches(actual, expected) {
		return state.ErrRecovery
	}
	if r.Input.Credential.Mode == "explicit" {
		id := r.Attempt.CredentialCopy
		if id == nil {
			return state.ErrRecovery
		}
		secret, e := p.Client.CoreV1().Secrets(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if e != nil {
			return vmSafe(e)
		}
		if identity(secret) != *id || secret.DeletionTimestamp != nil || !p.copyMatches(secret, r) {
			return state.ErrRecovery
		}
	}
	return nil
}
