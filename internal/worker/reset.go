package worker

import (
	"reflect"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// ResetPod renders a restricted output-only writer from its persisted reservation.
func ResetPod(r state.Record) *corev1.Pod {
	z := r.Retry.Reset
	name := state.Name("reset", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	pod := &corev1.Pod{ObjectMeta: Metadata(r, r.Prime.Namespace, name, "reset"), Spec: corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyNever, ServiceAccountName: r.Retry.ServiceAccount, AutomountServiceAccountToken: ptr(false), ActiveDeadlineSeconds: ptr(int64(7200)),
		SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
		Volumes:         []corev1.Volume{{Name: "output", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Prime.Name}}}},
		Containers: []corev1.Container{{Name: "reset", Image: r.Retry.ResetImage, ImagePullPolicy: corev1.PullIfNotPresent, Args: []string{"--mode", z.Mode, "--invocation", z.InvocationID, "--output", "/output"}, TerminationMessagePath: "/dev/termination-log", TerminationMessagePolicy: corev1.TerminationMessageReadFile,
			SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
			Resources:       corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("32Mi")}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("64Mi")}},
		}},
	}}
	pod.Finalizers = []string{WriterFinalizer}
	if r.SchemaVersion == 1 {
		pod.Spec.SecurityContext.RunAsUser = ptr(int64(65532))
		pod.Spec.SecurityContext.RunAsGroup = ptr(int64(65532))
		pod.Spec.SecurityContext.FSGroup = ptr(int64(65532))
	} else {
		pod.Annotations["openshift.io/required-scc"] = "restricted-v2"
	}
	if z.Mode == "Block" {
		pod.Spec.Containers[0].VolumeDevices = []corev1.VolumeDevice{{Name: "output", DevicePath: "/output"}}
	} else {
		pod.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: "output", MountPath: "/output"}}
	}
	return pod
}

// ResetMatches verifies fixture reset Pods; target SCC admission is checked by the provider.
func ResetMatches(actual, desired *corev1.Pod) bool {
	return Matches(actual, desired) && reflect.DeepEqual(actual.Spec.Containers[0].VolumeDevices, desired.Spec.Containers[0].VolumeDevices) && reflect.DeepEqual(actual.Spec.ActiveDeadlineSeconds, desired.Spec.ActiveDeadlineSeconds) && reflect.DeepEqual(actual.Spec.Containers[0].Resources, desired.Spec.Containers[0].Resources) && reflect.DeepEqual(actual.Spec.Affinity, desired.Spec.Affinity) && reflect.DeepEqual(actual.Spec.NodeSelector, desired.Spec.NodeSelector)
}
