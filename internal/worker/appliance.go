package worker

import (
	"encoding/json"
	"reflect"

	"github.com/redhat-cop/bootc-volume-populator/internal/appliance"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// WriterFinalizer retains the exact Pod until its terminal state is durable.
const WriterFinalizer = state.Prefix + "retain-writer"

func applianceMetadata(r state.Record, role string) metav1.ObjectMeta {
	m := Metadata(r, r.Prime.Namespace, state.Name(role, r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence), role)
	m.Annotations[state.Prefix+"invocation-id"] = r.Attempt.Appliance.InvocationID
	return m
}

// ApplianceConfig contains only closed, immutable request data, never executable text.
func ApplianceConfig(r state.Record) (*corev1.ConfigMap, error) {
	if r.Attempt == nil || r.Attempt.Appliance == nil || r.Input == nil || r.StorageAdmission() == nil || r.StorageAdmission().Profile == nil {
		return nil, state.ErrRecovery
	}
	a := r.Attempt.Appliance
	p := a.Invocation.Storage.Profile
	if a.Invocation.LogLevel != "info" && a.Invocation.LogLevel != "debug" {
		return nil, state.ErrRecovery
	}
	cfg := appliance.Config{SchemaVersion: 4, InvocationID: a.InvocationID, RequestUID: r.Request.UID, AttemptSequence: r.Attempt.Sequence, SourceDigest: r.Input.ResolvedDigest, BuilderImage: a.Invocation.BuilderImage, BuilderArchiveSHA256: a.Invocation.BuilderArchiveSHA256, TrustSHA256: a.Invocation.TrustSHA256, RuntimeSHA256: a.Invocation.RuntimeSHA256, RequestedBytes: p.OutputBytes, ScratchBytes: p.ScratchBytes, DeadlineSeconds: a.Invocation.DeadlineSeconds, CredentialMode: r.Input.Credential.Mode, CredentialType: r.Input.Credential.Type, OutputMode: string(p.OutputMode), LogLevel: a.Invocation.LogLevel}
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if _, err = appliance.DecodeConfig(data, false); err != nil {
		return nil, state.ErrRecovery
	}
	return &corev1.ConfigMap{ObjectMeta: applianceMetadata(r, "configuration"), Immutable: ptr(true), Data: map[string]string{"request.json": string(data)}}, nil
}

// ApplianceConfigMatches rejects replacement, executable additions and mutable data.
func ApplianceConfigMatches(actual, expected *corev1.ConfigMap) bool {
	if actual.Name != expected.Name || actual.Namespace != expected.Namespace || len(actual.OwnerReferences) != 0 || actual.Immutable == nil || !*actual.Immutable || len(actual.BinaryData) != 0 || !reflect.DeepEqual(actual.Data, expected.Data) {
		return false
	}
	for k, v := range expected.Labels {
		if actual.Labels[k] != v {
			return false
		}
	}
	for k, v := range expected.Annotations {
		if actual.Annotations[k] != v {
			return false
		}
	}
	return true
}

// AppliancePod gives the packaged launcher only its two PVCs, data and selected credentials.
func AppliancePod(r state.Record) (*corev1.Pod, error) {
	if r.Attempt == nil || r.Attempt.Appliance == nil || r.Attempt.Appliance.ConfigMap == nil || r.Attempt.Scratch == nil || r.Input == nil || r.StorageAdmission() == nil || r.StorageAdmission().Profile == nil {
		return nil, state.ErrRecovery
	}
	a := r.Attempt.Appliance
	p := a.Invocation.Storage.Profile
	pod := &corev1.Pod{ObjectMeta: applianceMetadata(r, "worker"), Spec: corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyNever, ServiceAccountName: a.Invocation.ServiceAccount, AutomountServiceAccountToken: ptr(false), ActiveDeadlineSeconds: ptr(int64(a.Invocation.DeadlineSeconds + 90)), TerminationGracePeriodSeconds: ptr(int64(40)),
		SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
		Volumes: []corev1.Volume{
			{Name: "configuration", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: a.ConfigMap.Name}, DefaultMode: ptr(int32(0444))}}},
			{Name: "work", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("20Gi"))}}},
			{Name: "scratch", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Attempt.Scratch.Name}}},
			{Name: "output", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Prime.Name}}}},
		Containers: []corev1.Container{{Name: "appliance", Image: a.Invocation.Image, ImagePullPolicy: corev1.PullIfNotPresent, Env: []corev1.EnvVar{{Name: "POD_UID", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{APIVersion: "v1", FieldPath: "metadata.uid"}}}},
			SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
			Resources:       *a.Invocation.Resources.DeepCopy(),
			VolumeMounts:    []corev1.VolumeMount{{Name: "configuration", MountPath: "/config", ReadOnly: true}, {Name: "work", MountPath: "/work"}}, VolumeDevices: []corev1.VolumeDevice{{Name: "scratch", DevicePath: "/dev/bootc-scratch"}, {Name: "output", DevicePath: "/dev/bootc-output"}}, TerminationMessagePath: "/dev/termination-log", TerminationMessagePolicy: corev1.TerminationMessageReadFile}}}}
	pod.Finalizers = []string{WriterFinalizer}
	pod.Annotations["openshift.io/required-scc"] = "restricted-v2"
	c := &pod.Spec.Containers[0]
	if p.OutputMode == corev1.PersistentVolumeFilesystem {
		c.VolumeDevices = c.VolumeDevices[:1]
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "output", MountPath: "/output"})
	}
	if p.SelectedNode != "" {
		pod.Spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchFields: []corev1.NodeSelectorRequirement{{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{p.SelectedNode}}}}}}}}
	}
	if r.Attempt.TrustBundle != nil {
		pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: "trust", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: r.Attempt.TrustBundle.Name, Items: []corev1.KeyToPath{{Key: "ca.crt", Path: "ca-bundle.crt"}}, DefaultMode: ptr(int32(0444))}}})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "trust", MountPath: "/trust", ReadOnly: true})
	}
	if r.Input.Credential.Mode != "anonymous" {
		name := r.Input.Credential.Name
		if r.Input.Credential.Mode == "explicit" {
			name = state.Name("credentials", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
		}
		key := corev1.DockerConfigJsonKey
		if r.Input.Credential.Type == string(corev1.SecretTypeDockercfg) {
			key = corev1.DockerConfigKey
		}
		pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: "credentials", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: name, Items: []corev1.KeyToPath{{Key: key, Path: key}}, DefaultMode: ptr(int32(0440))}}})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "credentials", MountPath: "/credentials", ReadOnly: true})
	}
	return pod, nil
}

// ApplianceVerifier uses the shared read-only disk layout with a distinct expectation contract.
func ApplianceVerifier(r state.Record) *corev1.Pod {
	a := r.Attempt.Appliance
	// Reuse the frozen verifier resource profile, not VM runtime or result identity.
	legacy := r
	attempt := *r.Attempt
	legacy.Attempt = &attempt
	legacy.Attempt.VM = &state.VMRuntime{InvocationID: a.InvocationID, Invocation: state.VMInvocation{VerifierImage: a.Invocation.VerifierImage, ServiceAccount: a.Invocation.ServiceAccount, Storage: a.Invocation.Storage}}
	pod := Verifier(legacy)
	expected, _ := json.Marshal(r.ApplianceExpectation())
	pod.Spec.Containers[0].Args[0] = "--appliance-expectation"
	pod.Spec.Containers[0].Args[1] = string(expected)
	return pod
}
