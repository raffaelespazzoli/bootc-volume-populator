package worker

import (
	"reflect"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// ConverterContainerName is the privileged conversion container.
const ConverterContainerName = "converter"

// ConverterEntrypointVolume is the ConfigMap-mounted conversion script.
const ConverterEntrypointVolume = "entrypoint"

// ConverterEntrypointMountPath is where the chart ConfigMap is mounted.
const ConverterEntrypointMountPath = "/var/run/bootc-entrypoint"

// ConverterEntrypointScript is the bash path invoked as the container command.
const ConverterEntrypointScript = ConverterEntrypointMountPath + "/entrypoint.sh"

// ConverterTerminationMessagePath is outside /dev because privileged pods
// remount host /dev and wipe the kubelet-managed /dev/termination-log file.
const ConverterTerminationMessagePath = "/var/run/bootc/termination-log"

// ModeConverter launches the Story 1.17-shaped privileged image-builder worker.
const ModeConverter = "converter"

// ConverterEntrypointCommand runs the chart-managed ConfigMap script.
func ConverterEntrypointCommand() []string {
	return []string{"/bin/bash", ConverterEntrypointScript}
}

// ConverterPod creates a privileged, tokenless converter with scratch + output mounts.
// emptyDir backs /store, /rpmmd, and container storage (bib chcon fails on many CSI PVCs).
// defaultSecret is the controller-namespace install default (may be empty).
// entrypointConfigMap is the release ConfigMap that carries entrypoint.sh.
// Workers mount only that Secret when selection is default; anonymous mounts nothing.
func ConverterPod(r state.Record, image, serviceAccount, defaultSecret, entrypointConfigMap string, resources corev1.ResourceRequirements) *corev1.Pod {
	if r.Attempt.Invocation != nil {
		image = r.Attempt.Invocation.Image
		serviceAccount = r.Attempt.Invocation.ServiceAccount
	}
	name := state.Name("worker", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	runID := r.Request.UID
	if r.Attempt.Invocation != nil && r.Attempt.Invocation.RunID != "" {
		runID = r.Attempt.Invocation.RunID
	}
	source := ""
	if r.Input != nil {
		source = r.Input.ResolvedDigest
	}
	mode := "filesystem"
	if r.Attempt.Invocation != nil && r.Attempt.Invocation.OutputMode == "block" {
		mode = "block"
	}
	if resources.Requests == nil {
		resources.Requests = corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2"), corev1.ResourceMemory: resource.MustParse("8Gi")}
	}
	if resources.Limits == nil {
		resources.Limits = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("16Gi")}
	}
	pod := &corev1.Pod{
		ObjectMeta: Metadata(r, r.Prime.Namespace, name, "worker"),
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			ServiceAccountName:           serviceAccount,
			AutomountServiceAccountToken: ptr(false),
			ActiveDeadlineSeconds:        ptr(int64(3600)),
			NodeSelector:                 map[string]string{"kubernetes.io/arch": "amd64"},
			Containers: []corev1.Container{{
				Name:            ConverterContainerName,
				Image:           image,
				ImagePullPolicy: corev1.PullIfNotPresent,
				Command:         ConverterEntrypointCommand(),
				Env: []corev1.EnvVar{
					{Name: "SOURCE_IMAGE", Value: source},
					{Name: "RUN_ID", Value: runID},
					{Name: "ROOTFS", Value: "ext4"},
					{Name: "OUTPUT_MODE", Value: mode},
				},
				SecurityContext: &corev1.SecurityContext{Privileged: ptr(true), AllowPrivilegeEscalation: ptr(true)},
				Resources:       resources,
				VolumeMounts: []corev1.VolumeMount{
					{Name: ConverterEntrypointVolume, MountPath: ConverterEntrypointMountPath, ReadOnly: true},
					{Name: "scratch", MountPath: "/scratch"},
					{Name: "containers", MountPath: "/var/lib/containers"},
					{Name: "store", MountPath: "/store"},
					{Name: "rpmmd", MountPath: "/rpmmd"},
				},
				TerminationMessagePath:   ConverterTerminationMessagePath,
				TerminationMessagePolicy: corev1.TerminationMessageReadFile,
			}},
			Volumes: []corev1.Volume{
				{Name: ConverterEntrypointVolume, VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: entrypointConfigMap}, Items: []corev1.KeyToPath{{Key: "entrypoint.sh", Path: "entrypoint.sh"}}, DefaultMode: ptr(int32(0555))}}},
				{Name: "scratch", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Attempt.Scratch.Name}}},
				{Name: "output", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Prime.Name}}},
				{Name: "containers", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
				{Name: "store", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
				{Name: "rpmmd", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
			},
		},
	}
	pod.Annotations["openshift.io/required-scc"] = "privileged"
	if r.Attempt.Invocation != nil && r.Attempt.Invocation.StopVersion == 1 {
		pod.Finalizers = []string{WriterFinalizer}
	}
	c := &pod.Spec.Containers[0]
	if mode == "block" {
		c.VolumeDevices = []corev1.VolumeDevice{{Name: "output", DevicePath: "/var/block/output"}}
		c.Env = append(c.Env, corev1.EnvVar{Name: "OUTPUT_BLOCK", Value: "/var/block/output"})
	} else {
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "output", MountPath: "/output"})
		c.Env = append(c.Env, corev1.EnvVar{Name: "OUTPUT_DIR", Value: "/output"})
	}
	if r.Attempt != nil && r.Attempt.TrustBundle != nil {
		pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: "trust", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: r.Attempt.TrustBundle.Name, Items: []corev1.KeyToPath{{Key: "ca.crt", Path: "ca.crt"}}, DefaultMode: ptr(int32(0440))}}})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "trust", MountPath: "/var/run/bootc-trust", ReadOnly: true})
	}
	// Entrypoint normalizes the install-default dockerconfig into --authfile.
	if r.Input != nil && r.Input.Credential.Mode == "default" {
		credName := r.Input.Credential.Name
		if credName == "" {
			credName = defaultSecret
		}
		if credName != "" {
			pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: "credentials-default", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: credName, DefaultMode: ptr(int32(0440))}}})
			c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "credentials-default", MountPath: "/var/run/bootc-credentials/default", ReadOnly: true})
		}
	}
	return pod
}

// ConverterMatches verifies immutable converter invocation before adoption or completion.
func ConverterMatches(actual, expected *corev1.Pod) bool {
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
	if ac.Name != ConverterContainerName || ac.Name != bc.Name || ac.Image != bc.Image || !reflect.DeepEqual(ac.Command, ConverterEntrypointCommand()) || !reflect.DeepEqual(ac.Command, bc.Command) || !reflect.DeepEqual(ac.Env, bc.Env) || !reflect.DeepEqual(ac.VolumeMounts, bc.VolumeMounts) || !reflect.DeepEqual(ac.VolumeDevices, bc.VolumeDevices) || !reflect.DeepEqual(a.Volumes, b.Volumes) {
		return false
	}
	if ac.SecurityContext == nil || ac.SecurityContext.Privileged == nil || !*ac.SecurityContext.Privileged {
		return false
	}
	return ac.TerminationMessagePath == bc.TerminationMessagePath && ac.TerminationMessagePolicy == bc.TerminationMessagePolicy
}

// DesiredPod returns the worker Pod for the configured mode.
func DesiredPod(r state.Record, mode, image, serviceAccount, defaultSecret, entrypointConfigMap string, resources corev1.ResourceRequirements) *corev1.Pod {
	if mode == ModeConverter {
		return ConverterPod(r, image, serviceAccount, defaultSecret, entrypointConfigMap, resources)
	}
	return Pod(r, image, serviceAccount)
}

// MatchesMode verifies the live Pod against the desired shape for mode.
func MatchesMode(mode string, actual, expected *corev1.Pod) bool {
	if mode == ModeConverter {
		return ConverterMatches(actual, expected)
	}
	return Matches(actual, expected)
}

// WorkerContainerName is the container that writes the termination outcome.
func WorkerContainerName(mode string) string {
	if mode == ModeConverter {
		return ConverterContainerName
	}
	return ContainerName
}

// OutputModeForClaim maps PVC volumeMode to converter OUTPUT_MODE.
func OutputModeForClaim(claim *corev1.PersistentVolumeClaim) string {
	if claim != nil && claim.Spec.VolumeMode != nil && *claim.Spec.VolumeMode == corev1.PersistentVolumeBlock {
		return "block"
	}
	return "filesystem"
}
