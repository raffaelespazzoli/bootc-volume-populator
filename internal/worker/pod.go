// Package worker defines the immutable, unprivileged fixture invocation.
package worker

import (
	"reflect"
	"strconv"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ContainerName selects the only accepted termination result.
const ContainerName = "fixture"

func ptr[T any](v T) *T { return &v }

// Metadata indexes resources without creating a garbage collection ownership chain.
func Metadata(r state.Record, namespace, name, component string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: map[string]string{state.Prefix + "installation-id": r.InstallationID, state.Prefix + "request-uid": r.Request.UID, state.Prefix + "component": component}, Annotations: map[string]string{state.Prefix + "request-namespace": r.Request.Namespace, state.Prefix + "request-name": r.Request.Name, state.Prefix + "attempt-sequence": strconv.Itoa(r.Attempt.Sequence)}}
}

// Pod creates a single non-restarting writer with no token or controller identity.
func Pod(r state.Record, image, serviceAccount string) *corev1.Pod {
	if r.Attempt.Invocation != nil {
		image = r.Attempt.Invocation.Image
		serviceAccount = r.Attempt.Invocation.ServiceAccount
	}
	name := state.Name("worker", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	pod := &corev1.Pod{ObjectMeta: Metadata(r, r.Prime.Namespace, name, "worker"), Spec: corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyNever, ServiceAccountName: serviceAccount, AutomountServiceAccountToken: ptr(false),
		SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(65532)), RunAsGroup: ptr(int64(65532)), FSGroup: ptr(int64(65532)), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
		Containers: []corev1.Container{{Name: ContainerName, Image: image, ImagePullPolicy: corev1.PullIfNotPresent, Args: []string{"--source", r.Input.ResolvedDigest, "--output", "/output/disk.raw", "--scratch", "/scratch", "--result", "/dev/termination-log"},
			SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
			Resources:       corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("32Mi")}},
			VolumeMounts:    []corev1.VolumeMount{{Name: "output", MountPath: "/output"}, {Name: "scratch", MountPath: "/scratch"}}, TerminationMessagePath: "/dev/termination-log", TerminationMessagePolicy: corev1.TerminationMessageReadFile}},
		Volumes: []corev1.Volume{{Name: "output", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Prime.Name}}}, {Name: "scratch", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Attempt.Scratch.Name}}}},
	}}
	if r.Attempt.Invocation != nil && r.Attempt.Invocation.StopVersion == 1 {
		pod.Finalizers = []string{WriterFinalizer}
	}
	if r.Attempt.Invocation != nil && r.Attempt.Invocation.InsecureRegistry {
		pod.Spec.Containers[0].Args = append(pod.Spec.Containers[0].Args, "--insecure-registry")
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
		pod.Spec.Containers[0].VolumeMounts = append(pod.Spec.Containers[0].VolumeMounts, corev1.VolumeMount{Name: "credentials", MountPath: "/var/run/bootc-credentials", ReadOnly: true})
		pod.Spec.Containers[0].Args = append(pod.Spec.Containers[0].Args, "--credentials-directory", "/var/run/bootc-credentials", "--credential-type", r.Input.Credential.Type)
	}
	return pod
}

// Matches verifies immutable invocation and mounts before adoption or completion.
func Matches(actual, expected *corev1.Pod) bool {
	a, b := actual.Spec, expected.Spec
	if actual.Namespace != expected.Namespace || actual.Name != expected.Name || len(actual.OwnerReferences) != 0 || a.ServiceAccountName != b.ServiceAccountName || a.RestartPolicy != b.RestartPolicy || a.AutomountServiceAccountToken == nil || *a.AutomountServiceAccountToken || a.HostNetwork || a.HostPID || a.HostIPC || len(a.InitContainers) != 0 || len(a.EphemeralContainers) != 0 || len(a.Containers) != 1 || len(a.Volumes) != len(b.Volumes) {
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
	ac, bc := a.Containers[0], b.Containers[0]
	return ac.Name == bc.Name && ac.Image == bc.Image && reflect.DeepEqual(ac.Args, bc.Args) && len(ac.Command) == 0 && len(ac.Env) == 0 && len(ac.EnvFrom) == 0 && ac.RestartPolicy == nil && reflect.DeepEqual(ac.VolumeMounts, bc.VolumeMounts) && reflect.DeepEqual(a.Volumes, b.Volumes) && podSecurityMatches(a.SecurityContext, b.SecurityContext) && containerSecurityMatches(ac.SecurityContext, bc.SecurityContext) && ac.TerminationMessagePath == bc.TerminationMessagePath && ac.TerminationMessagePolicy == bc.TerminationMessagePolicy
}

func podSecurityMatches(a, b *corev1.PodSecurityContext) bool {
	if a == nil || b == nil {
		return false
	}
	return reflect.DeepEqual(a.RunAsNonRoot, b.RunAsNonRoot) && reflect.DeepEqual(a.RunAsUser, b.RunAsUser) && reflect.DeepEqual(a.RunAsGroup, b.RunAsGroup) && reflect.DeepEqual(a.FSGroup, b.FSGroup) && reflect.DeepEqual(a.SeccompProfile, b.SeccompProfile) && a.SELinuxOptions == nil && a.WindowsOptions == nil && len(a.Sysctls) == 0 && len(a.SupplementalGroups) == 0
}
func containerSecurityMatches(a, b *corev1.SecurityContext) bool {
	if a == nil || b == nil {
		return false
	}
	return (a.Privileged == nil || !*a.Privileged) && reflect.DeepEqual(a.AllowPrivilegeEscalation, b.AllowPrivilegeEscalation) && reflect.DeepEqual(a.ReadOnlyRootFilesystem, b.ReadOnlyRootFilesystem) && reflect.DeepEqual(a.Capabilities, b.Capabilities) && (a.ProcMount == nil || *a.ProcMount == corev1.DefaultProcMount) && a.RunAsUser == nil && a.RunAsGroup == nil && a.SELinuxOptions == nil && a.WindowsOptions == nil && a.SeccompProfile == nil
}
