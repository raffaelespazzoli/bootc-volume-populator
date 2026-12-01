package worker

import (
	"encoding/json"
	"strconv"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func verifierMetadata(r state.Record, name, component string) metav1.ObjectMeta {
	m := Metadata(r, r.Prime.Namespace, name, component)
	m.Annotations[state.Prefix+"invocation-id"] = r.Attempt.VM.InvocationID
	return m
}

// Verifier is the read-only Pod shape shared by the appliance verifier.
// ApplianceVerifier supplies a synthetic invocation; this does not create a KubeVirt VM.
func Verifier(r state.Record) *corev1.Pod {
	v := r.Attempt.VM
	expected, _ := json.Marshal(r.VMExpectation())
	name := state.Name("verifier", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	pod := &corev1.Pod{ObjectMeta: verifierMetadata(r, name, "verifier"), Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, ActiveDeadlineSeconds: ptr(int64(900)), ServiceAccountName: v.Invocation.ServiceAccount, AutomountServiceAccountToken: ptr(false), SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}}, Containers: []corev1.Container{{Name: "verifier", Image: v.Invocation.VerifierImage, Args: []string{"--expectation", string(expected)}, SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}, VolumeDevices: []corev1.VolumeDevice{{Name: "scratch", DevicePath: "/dev/scratch"}, {Name: "output", DevicePath: "/dev/output"}}, Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("64Mi")}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("128Mi")}}, TerminationMessagePath: "/dev/termination-log", TerminationMessagePolicy: corev1.TerminationMessageReadFile}}, Volumes: []corev1.Volume{{Name: "scratch", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Attempt.Scratch.Name, ReadOnly: true}}}, {Name: "output", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Prime.Name, ReadOnly: true}}}}}}
	if v.Invocation.Storage != nil && v.Invocation.Storage.Profile != nil {
		p := v.Invocation.Storage.Profile
		c := &pod.Spec.Containers[0]
		c.Args = append(c.Args, "--output-bytes", strconv.FormatInt(p.OutputDeviceBytes, 10))
		if p.OutputMode == corev1.PersistentVolumeFilesystem {
			c.Args = append(c.Args, "--output-mode", "Filesystem", "--output", "/output/disk.img")
			c.VolumeDevices = c.VolumeDevices[:1]
			c.VolumeMounts = []corev1.VolumeMount{{Name: "output", MountPath: "/output", ReadOnly: true}}
		}
		if p.SelectedNode != "" {
			pod.Spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchFields: []corev1.NodeSelectorRequirement{{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{p.SelectedNode}}}}}}}}
		}
	}
	pod.Annotations["openshift.io/required-scc"] = "restricted-v2"
	return pod
}
