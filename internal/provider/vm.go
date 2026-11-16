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
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

func vmMatches(actual, desired *unstructured.Unstructured) bool {
	if actual.GetName() != desired.GetName() || actual.GetNamespace() != desired.GetNamespace() || len(actual.GetOwnerReferences()) != 0 || !worker.ContainsVM(actual.Object["spec"], desired.Object["spec"]) {
		return false
	}
	for k, v := range desired.GetLabels() {
		if actual.GetLabels()[k] != v {
			return false
		}
	}
	for k, v := range desired.GetAnnotations() {
		if actual.GetAnnotations()[k] != v {
			return false
		}
	}
	devices, _, _ := unstructured.NestedMap(actual.Object, "spec", "template", "spec", "domain", "devices")
	for _, key := range []string{"hostDevices", "gpus"} {
		if _, ok := devices[key]; ok {
			return false
		}
	}
	return true
}

func (p *Provider) ensureVM(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if p.VMClient == nil {
		return state.ErrRecovery
	}
	payload, err := worker.VMPayload(r)
	if err != nil {
		return err
	}
	actual, e := p.Client.CoreV1().Secrets(p.Store.Namespace).Get(ctx, payload.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		if r.Attempt.VM.PayloadSecret != nil {
			return state.ErrRecovery
		}
		actual, e = p.Client.CoreV1().Secrets(p.Store.Namespace).Create(ctx, payload, metav1.CreateOptions{})
	}
	if e != nil {
		return vmSafe(e)
	}
	if !worker.PayloadSecretMatches(actual, payload) || r.Attempt.VM.PayloadSecret != nil && identity(actual) != *r.Attempt.VM.PayloadSecret {
		return state.ErrRecovery
	}
	if r.Attempt.VM.PayloadSecret == nil {
		id := identity(actual)
		r.Attempt.VM.PayloadSecret = &id
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return vmSafe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return vmSafe(err)
		}
	}
	desired, err := worker.VM(r)
	if err != nil {
		return err
	}
	vm, e := p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Get(ctx, desired.GetName(), metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		// A prior create intent may have produced a writer whose VM was then
		// deleted. NotFound cannot exclude a surviving VMI/launcher, so only
		// the call that first persists this intent may issue Create.
		if r.Attempt.Worker != nil || r.Attempt.VM.CreateRequestedAt != "" {
			return state.ErrRecovery
		}
		if r.Attempt.VM.CreateRequestedAt == "" {
			r.Attempt.VM.CreateRequestedAt = time.Now().UTC().Format(time.RFC3339)
			if _, err = p.Store.Save(ctx, cm, r); err != nil {
				return vmSafe(err)
			}
			cm, r, err = p.Store.Load(ctx, r.Request)
			if err != nil {
				return vmSafe(err)
			}
		}
		vm, e = p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	}
	if e != nil {
		return vmSafe(e)
	}
	if !vmMatches(vm, desired) || r.Attempt.Worker != nil && identity(vm) != *r.Attempt.Worker {
		return state.ErrRecovery
	}
	if r.Attempt.Worker == nil {
		id := identity(vm)
		r.Attempt.Worker = &id
		r.Attempt.State = "running"
		r.Cleanup.Worker = "pending"
		r.Stage = "provisioning"
		r.Reason = "Provisioning"
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return vmSafe(err)
		}
	}
	return p.project(ctx, r)
}

// observeVM retains API identities before accepting positive terminal evidence.
func (p *Provider) observeVM(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (*corev1.ConfigMap, state.Record, bool, error) {
	if p.VMClient == nil || r.Attempt.Worker == nil {
		return cm, r, false, state.ErrRecovery
	}
	attemptCopy := *r.Attempt
	r.Attempt = &attemptCopy
	original := r.Attempt.VM
	vm, err := p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
	if err != nil {
		return cm, r, false, vmSafe(err)
	}
	desired, err := worker.VM(r)
	// Durable stop intent may precede discovery or a failed Halted update.
	// Observe the exact original Once VM during that pending transition too.
	if err == nil && r.Attempt.VM.StopRequestedAt != "" && r.Attempt.VM.WritersStoppedAt == "" {
		strategy, _, _ := unstructured.NestedString(vm.Object, "spec", "runStrategy")
		if strategy == "Once" {
			_ = unstructured.SetNestedField(desired.Object, "Once", "spec", "runStrategy")
		}
	}
	if err != nil || identity(vm) != *r.Attempt.Worker || !vmMatches(vm, desired) {
		return cm, r, false, state.ErrRecovery
	}
	vmis, err := p.VMClient.Resource(worker.VMIResource).Namespace(p.Store.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return cm, r, false, vmSafe(err)
	}
	var found *unstructured.Unstructured
	for j := range vmis.Items {
		v := &vmis.Items[j]
		for _, owner := range v.GetOwnerReferences() {
			if string(owner.UID) == r.Attempt.Worker.UID {
				if found != nil {
					return cm, r, false, state.ErrRecovery
				}
				found = v
			}
		}
	}
	if found == nil && r.Attempt.VM.VMI == nil && r.Attempt.VM.StopRequestedAt == "" {
		// Initial scheduling has not produced an identity yet. The immutable
		// controller deadline bounds this wait; it is not a contradiction.
		return cm, r, false, nil
	}
	if found == nil && (r.Attempt.VM.StopRequestedAt == "" || r.Attempt.VM.VMI == nil || len(r.Attempt.VM.Launchers) == 0) {
		return cm, r, false, state.ErrRecovery
	}
	v := *r.Attempt.VM
	v.Launchers = append([]state.Identity(nil), v.Launchers...)
	r.Attempt.VM = &v
	id := state.Identity{}
	if found != nil {
		id = identity(found)
	} else {
		id = *v.VMI
	}
	if v.VMI != nil && *v.VMI != id {
		return cm, r, false, state.ErrRecovery
	}
	v.VMI = &id
	expectedSpec, _, _ := unstructured.NestedMap(desired.Object, "spec", "template", "spec")
	if found != nil && !worker.ContainsVM(found.Object["spec"], expectedSpec) {
		return cm, r, false, state.ErrRecovery
	}
	if found != nil {
		node, _, _ := unstructured.NestedString(found.Object, "status", "nodeName")
		if !placementMatches(r, node) {
			return cm, r, false, state.ErrRecovery
		}
		devices, _, _ := unstructured.NestedMap(found.Object, "spec", "domain", "devices")
		for _, key := range []string{"hostDevices", "gpus"} {
			if _, ok := devices[key]; ok {
				return cm, r, false, state.ErrRecovery
			}
		}
	}
	// Persist independently validated identity before later fallible observations.
	if !reflect.DeepEqual(original, &v) {
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, false, vmSafe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return cm, r, false, vmSafe(err)
		}
		original = r.Attempt.VM
		v = *original
		r.Attempt.VM = &v
	}
	pods, err := p.Client.CoreV1().Pods(p.Store.Namespace).List(ctx, metav1.ListOptions{LabelSelector: "kubevirt.io/created-by=" + id.UID})
	if err != nil {
		return cm, r, false, vmSafe(err)
	}
	// The accepted target uses one launcher per VMI. Rescheduling that introduces
	// another launcher is retained for manual recovery instead of another writer.
	if len(pods.Items) != 1 {
		phase := ""
		if found != nil {
			phase, _, _ = unstructured.NestedString(found.Object, "status", "phase")
		}
		if len(pods.Items) == 0 && len(v.Launchers) == 0 && found != nil && phase != "Succeeded" && phase != "Failed" && v.StopRequestedAt == "" {
			return cm, r, false, nil
		}
		return cm, r, false, state.ErrRecovery
	}
	pod := &pods.Items[0]
	launcher := identity(pod)
	if len(v.Launchers) > 0 && (len(v.Launchers) != 1 || v.Launchers[0] != launcher) {
		return cm, r, false, state.ErrRecovery
	}
	if !placementMatches(r, pod.Spec.NodeName) || !launcherAllowed(pod, r) {
		return cm, r, false, state.ErrRecovery
	}
	v.Launchers = []state.Identity{launcher}
	// Persist independently validated identity before later fallible observations.
	if !reflect.DeepEqual(original, &v) {
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, false, vmSafe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return cm, r, false, vmSafe(err)
		}
		original = r.Attempt.VM
		v = *original
		r.Attempt.VM = &v
	}
	vmiStopped := false
	if found != nil {
		phase, _, _ := unstructured.NestedString(found.Object, "status", "phase")
		vmiStopped = phase == "Succeeded" || phase == "Failed"
	} else {
		status, _, _ := unstructured.NestedString(vm.Object, "status", "printableStatus")
		observed, _, _ := unstructured.NestedInt64(vm.Object, "status", "observedGeneration")
		vmiStopped = v.StopRequestedAt != "" && status == "Stopped" && observed >= vm.GetGeneration()
	}
	terminal := vmiStopped && (pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed)
	if terminal {
		all, err := p.Client.CoreV1().Pods(p.Store.Namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return cm, r, false, vmSafe(err)
		}
		for _, item := range all.Items {
			if item.Status.Phase == corev1.PodSucceeded || item.Status.Phase == corev1.PodFailed {
				continue
			}
			if v.Verifier != nil && identity(&item) == *v.Verifier {
				continue
			}
			for _, vol := range item.Spec.Volumes {
				if vol.PersistentVolumeClaim != nil && (vol.PersistentVolumeClaim.ClaimName == r.Prime.Name || vol.PersistentVolumeClaim.ClaimName == r.Attempt.Scratch.Name) {
					return cm, r, false, state.ErrRecovery
				}
			}
		}
		for _, item := range vmis.Items {
			ph, _, _ := unstructured.NestedString(item.Object, "status", "phase")
			if ph == "Succeeded" || ph == "Failed" {
				continue
			}
			vols, _, _ := unstructured.NestedSlice(item.Object, "spec", "volumes")
			for _, raw := range vols {
				vol := raw.(map[string]any)
				pvc, ok := vol["persistentVolumeClaim"].(map[string]any)
				if ok && (pvc["claimName"] == r.Prime.Name || pvc["claimName"] == r.Attempt.Scratch.Name) {
					return cm, r, false, state.ErrRecovery
				}
			}
		}
		if v.WritersStoppedAt == "" {
			v.WritersStoppedAt = time.Now().UTC().Format(time.RFC3339)
		}
	}
	if !reflect.DeepEqual(original, &v) {
		if _, err = p.Store.Save(ctx, cm, r); err != nil {
			return cm, r, false, vmSafe(err)
		}
		cm, r, err = p.Store.Load(ctx, r.Request)
		if err != nil {
			return cm, r, false, vmSafe(err)
		}
	}
	return cm, r, terminal, nil
}

func launcherAllowed(pod *corev1.Pod, r state.Record) bool {
	if r.Attempt.VM.VMI == nil || pod.Labels["kubevirt.io/created-by"] != r.Attempt.VM.VMI.UID || pod.Annotations["openshift.io/scc"] != "kubevirt-controller" || pod.Spec.AutomountServiceAccountToken == nil || *pod.Spec.AutomountServiceAccountToken || pod.Spec.HostNetwork || pod.Spec.HostPID || pod.Spec.HostIPC || len(pod.Spec.EphemeralContainers) != 0 {
		return false
	}
	owned := false
	for _, o := range pod.OwnerReferences {
		if string(o.UID) == r.Attempt.VM.VMI.UID {
			owned = true
		}
	}
	if !owned {
		return false
	}
	sc := pod.Spec.SecurityContext
	if sc == nil || sc.RunAsUser == nil || *sc.RunAsUser != 107 || sc.RunAsNonRoot == nil || !*sc.RunAsNonRoot || sc.RunAsGroup == nil || *sc.RunAsGroup != 107 || sc.FSGroup == nil || *sc.FSGroup != 107 || len(sc.Sysctls) > 0 || sc.SELinuxOptions != nil || len(sc.SupplementalGroups) > 0 || sc.SeccompProfile == nil || sc.SeccompProfile.Type != corev1.SeccompProfileTypeLocalhost || sc.SeccompProfile.LocalhostProfile == nil || *sc.SeccompProfile.LocalhostProfile != "kubevirt/kubevirt.json" {
		return false
	}
	claims := map[string]bool{r.Prime.Name: true, r.Attempt.Scratch.Name: true}
	secrets := map[string]bool{r.Attempt.VM.PayloadSecret.Name: true}
	if r.Input.Credential.Mode == "default" {
		secrets[r.Input.Credential.Name] = true
	}
	if r.Input.Credential.Mode == "explicit" {
		secrets[r.Attempt.CredentialCopy.Name] = true
	}
	for _, vol := range pod.Spec.Volumes {
		switch {
		case vol.PersistentVolumeClaim != nil:
			if !claims[vol.PersistentVolumeClaim.ClaimName] {
				return false
			}
		case vol.Secret != nil:
			if !secrets[vol.Secret.SecretName] {
				return false
			}
		case vol.EmptyDir != nil:
		default:
			return false
		}
	}
	containers := append(append([]corev1.Container(nil), pod.Spec.Containers...), pod.Spec.InitContainers...)
	allowedNames := map[string]bool{"compute": true, "volumeroot": true, "guest-console-log": true, "container-disk-binary": true, "volumeroot-init": true}
	if r.Input.Credential.Mode != "anonymous" {
		allowedNames["virtiofs-credentials"] = true
	}
	if len(containers) != len(allowedNames) {
		return false
	}
	for _, c := range containers {
		if !allowedNames[c.Name] {
			return false
		}
		delete(allowedNames, c.Name)
		s := c.SecurityContext
		if s == nil || s.Privileged != nil && *s.Privileged || s.AllowPrivilegeEscalation == nil || *s.AllowPrivilegeEscalation || s.RunAsUser != nil && *s.RunAsUser != 107 || s.RunAsGroup != nil && *s.RunAsGroup != 107 || s.RunAsNonRoot != nil && !*s.RunAsNonRoot || s.SELinuxOptions != nil || s.WindowsOptions != nil || s.ProcMount != nil && *s.ProcMount != corev1.DefaultProcMount || s.SeccompProfile != nil && !reflect.DeepEqual(s.SeccompProfile, sc.SeccompProfile) || s.Capabilities == nil || len(s.Capabilities.Drop) != 1 || s.Capabilities.Drop[0] != "ALL" {
			return false
		}
		for _, cap := range s.Capabilities.Add {
			if c.Name != "compute" || cap != "NET_BIND_SERVICE" {
				return false
			}
		}
	}
	return true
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
	// restricted-v2 supplies the namespace UID range at container level. Accept
	// that nonroot default, but retain exact comparison of all requested limits.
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

func (p *Provider) completeVM(ctx context.Context, cm *corev1.ConfigMap, r state.Record) (bool, error) {
	if r.Result != nil {
		return true, nil
	}
	if expired, err := p.expireVM(ctx, cm, r); expired || err != nil {
		return false, err
	}
	if err := p.checkMeasuredStorage(ctx, r); err != nil {
		return false, err
	}
	var stopped bool
	var err error
	cm, r, stopped, err = p.observeVM(ctx, cm, r)
	if err != nil {
		return false, err
	}
	if !stopped {
		return false, p.observeActiveDiagnostic(ctx, cm, r)
	}
	desired := worker.Verifier(r)
	pod, e := p.Client.CoreV1().Pods(p.Store.Namespace).Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(e) {
		if r.Attempt.VM.Verifier != nil {
			return false, state.ErrRecovery
		}
		pod, e = p.Client.CoreV1().Pods(p.Store.Namespace).Create(ctx, desired, metav1.CreateOptions{})
	}
	if e != nil {
		return false, vmSafe(e)
	}
	if !placementMatches(r, pod.Spec.NodeName) || !verifierMatches(pod, desired) || r.Attempt.VM.Verifier != nil && identity(pod) != *r.Attempt.VM.Verifier {
		return false, state.ErrRecovery
	}
	if r.Attempt.VM.Verifier == nil {
		id := identity(pod)
		r.Attempt.VM.Verifier = &id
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
	var result protocol.VMResult
	valid := false
	var exit int32 = -1
	for _, c := range pod.Status.ContainerStatuses {
		if c.Name == "verifier" && c.State.Terminated != nil {
			result, err = protocol.DecodeVMResult([]byte(c.State.Terminated.Message))
			exit = c.State.Terminated.ExitCode
			valid = err == nil && result.Matches(r.VMExpectation())
		}
	}
	if !valid || exit != 0 || result.Outcome != "succeeded" || result.ConverterExitCode != 0 || !result.SizeMatches(r.VMExpectation()) || pod.Status.Phase != corev1.PodSucceeded {
		reason := "ResultInvalid"
		if valid && result.Outcome == "failed" {
			r.Stage = result.Stage
			reason = result.Category
			if reason == "InternalError" {
				reason = "StateRecoveryRequired"
			}
		}
		if valid && result.SchemaVersion == 3 && result.Outcome == "failed" && result.Category == "InsufficientCapacity" && result.ConverterExitCode != 0 && result.Bytes == 0 && result.PlannedBytes >= 1048576 && result.OutputBytes > 0 && result.PlannedBytes > min(r.Attempt.VM.Invocation.OutputBytes, result.OutputBytes) {
			r.Attempt.VM.CapacityResult = &result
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
	v := r.Attempt.VM
	r.Prime.PV = &state.PVIdentity{Name: pv.Name, UID: string(pv.UID)}
	r.Result = &state.Result{AttemptSequence: r.Attempt.Sequence, WorkerUID: r.Attempt.Worker.UID, SourceUID: r.Input.Source.UID, ResolvedDigest: r.Input.ResolvedDigest, PrimeUID: r.Prime.UID, PV: *r.Prime.PV, Verified: true, Outcome: "succeeded", Stage: "verifying", Category: "Success", ObservedAt: time.Now().UTC().Format(time.RFC3339), VM: &state.VMVerification{PlannedBytes: result.PlannedBytes, OutputBytes: result.OutputBytes, InvocationID: v.InvocationID, PayloadSHA256: v.Invocation.PayloadSHA256, VMI: *v.VMI, Launchers: append([]state.Identity(nil), v.Launchers...), Verifier: *v.Verifier, ScratchUID: r.Attempt.Scratch.UID, Bytes: result.Bytes, SHA256: result.SHA256, WritersStoppedAt: v.WritersStoppedAt}}
	r.Attempt.State = "verified"
	r.Stage = "binding"
	r.Reason = "Binding"
	if _, err = p.Store.Save(ctx, cm, r); err != nil {
		return false, vmSafe(err)
	}
	return true, p.project(ctx, r)
}

// cleanupVM deliberately retains ambiguous/failed workers until positive cessation
// has been observed; it never guesses cessation from disappearance.
func (p *Provider) cleanupVM(ctx context.Context, cm *corev1.ConfigMap, r state.Record) error {
	if p.VMClient == nil || r.Attempt == nil || r.Attempt.VM == nil {
		return state.ErrRecovery
	}
	var recoveryErr error
	cm, r, recoveryErr = p.recoverVMResources(ctx, cm, r)
	if recoveryErr != nil {
		return recoveryErr
	}
	v := r.Attempt.VM
	if v.WritersStoppedAt == "" {
		if r.Attempt.Worker == nil && v.CreateRequestedAt != "" {
			desired, err := worker.VM(r)
			if err != nil {
				return err
			}
			actual, err := p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Get(ctx, desired.GetName(), metav1.GetOptions{})
			if err != nil {
				return vmSafe(err)
			}
			if !vmMatches(actual, desired) {
				return state.ErrRecovery
			}
			id := identity(actual)
			r.Attempt.Worker = &id
			r.Cleanup.Worker = "pending"
			if _, err = p.Store.Save(ctx, cm, r); err != nil {
				return vmSafe(err)
			}
			cm, r, err = p.Store.Load(ctx, r.Request)
			if err != nil {
				return vmSafe(err)
			}
			v = r.Attempt.VM
		}
		if r.Attempt.Worker != nil {
			if v.StopRequestedAt == "" {
				next, observed, stopped, err := p.observeVM(ctx, cm, r)
				// observeVM may have saved independently validated identities before
				// a later observation failed. Always reload before persisting stop intent.
				var loadErr error
				cm, r, loadErr = p.Store.Load(ctx, r.Request)
				if loadErr != nil {
					return vmSafe(loadErr)
				}
				v = r.Attempt.VM
				if err == nil {
					cm, r = next, observed
					v = r.Attempt.VM
					if stopped {
						return p.cleanupVM(ctx, cm, r)
					}
				}
				// Persist stop intent before changing the VM API. Missing observation does
				// not authorize cleanup; it still permits stopping the exact owned writer.
				v.StopRequestedAt = time.Now().UTC().Format(time.RFC3339)
				if _, err = p.Store.Save(ctx, cm, r); err != nil {
					return vmSafe(err)
				}
				cm, r, err = p.Store.Load(ctx, r.Request)
				if err != nil {
					return vmSafe(err)
				}
				v = r.Attempt.VM
			}
			desired, err := worker.VM(r)
			if err != nil {
				return err
			}
			actual, err := p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
			if err != nil {
				return vmSafe(err)
			}
			if identity(actual) != *r.Attempt.Worker {
				return state.ErrRecovery
			}
			strategy, _, _ := unstructured.NestedString(actual.Object, "spec", "runStrategy")
			if strategy == "Once" {
				before := desired.DeepCopy()
				_ = unstructured.SetNestedField(before.Object, "Once", "spec", "runStrategy")
				if !vmMatches(actual, before) {
					return state.ErrRecovery
				}
				// Stop intent may have been saved before the VMI/launcher existed,
				// or before a transient observation failure. Rediscover using the
				// same validation as normal observation on every pending stop.
				next, observed, stopped, err := p.observeVM(ctx, cm, r)
				if err != nil {
					return err
				}
				cm, r = next, observed
				if stopped {
					return p.cleanupVM(ctx, cm, r)
				}
				// KubeVirt may remove its launcher immediately after stop. Preserve
				// the validated executor until positive cessation is durably saved.
				if err := p.retainVMLauncher(ctx, r); err != nil {
					return err
				}
				_ = unstructured.SetNestedField(actual.Object, "Halted", "spec", "runStrategy")
				if _, err = p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Update(ctx, actual, metav1.UpdateOptions{}); err != nil {
					return vmSafe(err)
				}
				return errors.New("CleanupPending")
			}
			if !vmMatches(actual, desired) {
				return state.ErrRecovery
			}
			next, observed, stopped, err := p.observeVM(ctx, cm, r)
			if err != nil {
				return err
			}
			if !stopped {
				return errors.New("CleanupPending")
			}
			cm, r = next, observed
			v = r.Attempt.VM
		} else {
			r.Cleanup.Worker = "complete"
		}
	}
	pending := false
	deletePod := func(id *state.Identity) error {
		if id == nil {
			return nil
		}
		pod, e := p.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if apierrors.IsNotFound(e) {
			return nil
		}
		if e != nil {
			return vmSafe(e)
		}
		if identity(pod) != *id {
			return state.ErrRecovery
		}
		if v.Verifier != nil && *id == *v.Verifier {
			if !verifierMatches(pod, worker.Verifier(r)) {
				return state.ErrRecovery
			}
		} else if !launcherAllowed(pod, r) {
			return state.ErrRecovery
		}
		// A never-scheduled reader cannot have accessed storage. Validate its
		// complete admitted spec first, then cancel with both API preconditions.
		// Scheduled/running executors still require positive terminal evidence.
		terminal := pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
		unscheduledVerifier := v.Verifier != nil && *id == *v.Verifier && pod.Status.Phase == corev1.PodPending && pod.Spec.NodeName == "" && pod.Status.StartTime == nil && len(pod.Status.ContainerStatuses) == 0 && len(pod.Status.InitContainerStatuses) == 0 && len(pod.Status.EphemeralContainerStatuses) == 0
		if !terminal && !unscheduledVerifier {
			return errors.New("CleanupPending")
		}
		if hasWriterFinalizer(pod) {
			// This path is reachable only after WritersStoppedAt was saved.
			copy := pod.DeepCopy()
			copy.Finalizers = nil
			for _, f := range pod.Finalizers {
				if f != worker.WriterFinalizer {
					copy.Finalizers = append(copy.Finalizers, f)
				}
			}
			pod, e = p.Client.CoreV1().Pods(id.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
			if e != nil {
				return vmSafe(e)
			}
		}
		uid := types.UID(id.UID)
		rv := pod.ResourceVersion
		e = p.Client.CoreV1().Pods(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}})
		pending = true
		if apierrors.IsNotFound(e) {
			return nil
		}
		return vmSafe(e)
	}
	if err := deletePod(v.Verifier); err != nil {
		return err
	}
	for _, id := range v.Launchers {
		copy := id
		if err := deletePod(&copy); err != nil {
			return err
		}
	}
	if pending {
		return errors.New("CleanupPending")
	}
	if r.Attempt.Worker != nil && r.Cleanup.Worker != "complete" {
		vm, e := p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
		if e == nil {
			desired, err := worker.VM(r)
			if err != nil || identity(vm) != *r.Attempt.Worker || !vmMatches(vm, desired) {
				return state.ErrRecovery
			}
			uid := types.UID(r.Attempt.Worker.UID)
			rv := vm.GetResourceVersion()
			e = p.VMClient.Resource(worker.VMResource).Namespace(p.Store.Namespace).Delete(ctx, vm.GetName(), metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}})
			if e != nil {
				return vmSafe(e)
			}
			return errors.New("CleanupPending")
		}
		if !apierrors.IsNotFound(e) {
			return vmSafe(e)
		}
		r.Cleanup.Worker = "complete"
	}
	// Confirm the recorded VMI has disappeared after VM deletion before storage cleanup.
	if v.VMI != nil {
		_, e := p.VMClient.Resource(worker.VMIResource).Namespace(p.Store.Namespace).Get(ctx, v.VMI.Name, metav1.GetOptions{})
		if e == nil {
			return errors.New("CleanupPending")
		}
		if !apierrors.IsNotFound(e) {
			return vmSafe(e)
		}
	}
	for _, id := range []*state.Identity{v.PayloadSecret, r.Attempt.CredentialCopy} {
		if id == nil {
			continue
		}
		secret, e := p.Client.CoreV1().Secrets(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if apierrors.IsNotFound(e) {
			continue
		}
		if e != nil {
			return vmSafe(e)
		}
		if identity(secret) != *id {
			return state.ErrRecovery
		}
		if id == v.PayloadSecret {
			desired, err := worker.VMPayload(r)
			if err != nil || !worker.PayloadSecretMatches(secret, desired) {
				return state.ErrRecovery
			}
		} else if !p.copyMatches(secret, r) {
			return state.ErrRecovery
		}
		uid := types.UID(id.UID)
		rv := secret.ResourceVersion
		if e = p.Client.CoreV1().Secrets(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); e != nil {
			return vmSafe(e)
		}
		pending = true
	}
	if pending {
		return errors.New("CleanupPending")
	}
	if r.Attempt.CredentialCopy != nil {
		r.Cleanup.Credentials = "complete"
	}
	if r.Attempt.Scratch != nil && r.Cleanup.Scratch != "complete" {
		id := r.Attempt.Scratch
		claim, e := p.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
		if e == nil {
			if identity(claim) != *id || !p.scratchMatches(claim, p.scratch(r)) {
				return state.ErrRecovery
			}
			uid := types.UID(id.UID)
			rv := claim.ResourceVersion
			if e = p.Client.CoreV1().PersistentVolumeClaims(id.Namespace).Delete(ctx, id.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}}); e != nil {
				return vmSafe(e)
			}
			return errors.New("CleanupPending")
		}
		if !apierrors.IsNotFound(e) {
			return vmSafe(e)
		}
		r.Cleanup.Scratch = "complete"
	}
	_, err := p.Store.Save(ctx, cm, r)
	return vmSafe(err)
}

func placementMatches(r state.Record, node string) bool {
	if r.Attempt == nil || r.Attempt.VM == nil || r.Attempt.VM.Invocation.Storage == nil || r.Attempt.VM.Invocation.Storage.Profile == nil {
		return true
	}
	selected := r.Attempt.VM.Invocation.Storage.Profile.SelectedNode
	return selected == "" || node == "" || node == selected
}

// retainVMLauncher prevents loss of terminal evidence during an explicit stop.
// It changes only our finalizer, retaining KubeVirt ownership and other metadata.
func (p *Provider) retainVMLauncher(ctx context.Context, r state.Record) error {
	v := r.Attempt.VM
	if v.VMI == nil || len(v.Launchers) != 1 {
		return state.ErrRecovery
	}
	id := v.Launchers[0]
	pod, err := p.Client.CoreV1().Pods(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
	if err != nil {
		return vmSafe(err)
	}
	if identity(pod) != id || !launcherAllowed(pod, r) {
		return state.ErrRecovery
	}
	if hasWriterFinalizer(pod) {
		return nil
	}
	// Kubernetes disallows adding a finalizer after deletion begins. Never
	// claim this legacy/ambiguous executor's terminal evidence is retained.
	if pod.DeletionTimestamp != nil {
		return state.ErrRecovery
	}
	copy := pod.DeepCopy()
	copy.Finalizers = append(copy.Finalizers, worker.WriterFinalizer)
	// Update includes the observed UID and resourceVersion: a replacement or
	// concurrent mutation must fail rather than changing a different executor.
	_, err = p.Client.CoreV1().Pods(id.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
	return vmSafe(err)
}
