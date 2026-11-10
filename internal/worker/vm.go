package worker

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strconv"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

//go:embed payload/*.py
var vmPayload embed.FS

// VMResource and VMIResource are the pinned KubeVirt v1 API resources.
var VMResource = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines"}
var VMIResource = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances"}

// PayloadSHA256 identifies the exact embedded guest conversion implementation.
func PayloadSHA256() string {
	entries, _ := vmPayload.ReadDir("payload")
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		b, _ := vmPayload.ReadFile("payload/" + name)
		_, _ = h.Write([]byte(name + "\x00"))
		_, _ = h.Write(b)
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
func vmMetadata(r state.Record, name, component string) metav1.ObjectMeta {
	m := Metadata(r, r.Prime.Namespace, name, component)
	m.Annotations[state.Prefix+"invocation-id"] = r.Attempt.VM.InvocationID
	return m
}

// VMPayload creates immutable cloud-init without any registry credential material.
func VMPayload(r state.Record) (*corev1.Secret, error) {
	v := r.Attempt.VM
	if v == nil || v.Invocation.PayloadSHA256 != PayloadSHA256() || r.Input == nil {
		return nil, state.ErrRecovery
	}
	config := map[string]any{"invocationId": v.InvocationID, "requestUid": r.Request.UID, "attemptSequence": r.Attempt.Sequence, "sourceDigest": r.Input.ResolvedDigest, "payloadSHA256": v.Invocation.PayloadSHA256, "artifactBytes": v.Invocation.ArtifactBytes, "deadlineSeconds": v.Invocation.DeadlineSeconds, "builderImage": v.Invocation.BuilderImage, "scratchSerial": "scratch-" + v.InvocationID[:8], "outputSerial": "output-" + v.InvocationID[:8], "credentialMode": r.Input.Credential.Mode, "credentialType": r.Input.Credential.Type}
	cfg, err := json.Marshal(config)
	if err != nil {
		return nil, state.ErrRecovery
	}
	files := []any{map[string]any{"path": "/etc/bootc/config.json", "permissions": "0600", "content": string(cfg)}}
	entries, _ := vmPayload.ReadDir("payload")
	for _, e := range entries {
		data, _ := vmPayload.ReadFile("payload/" + e.Name())
		files = append(files, map[string]any{"path": "/var/lib/bootc-worker/" + e.Name(), "permissions": "0644", "content": string(data)})
	}
	unit := "[Unit]\nAfter=network-online.target\nWants=network-online.target\n[Service]\nType=oneshot\nExecStart=/usr/bin/python3 /var/lib/bootc-worker/supervisor.py\nTimeoutStartSec=" + strconv.Itoa(v.Invocation.DeadlineSeconds+90) + "\nTimeoutStopSec=30\nKillMode=control-group\nStandardOutput=null\nStandardError=null\nExecStopPost=/usr/bin/systemctl poweroff\n[Install]\nWantedBy=multi-user.target\n"
	files = append(files, map[string]any{"path": "/etc/systemd/system/bootc-converter.service", "permissions": "0644", "content": unit})
	cloud := map[string]any{"ssh_pwauth": false, "disable_root": true, "users": []any{}, "bootcmd": []any{[]string{"systemctl", "mask", "--now", "serial-getty@ttyS0.service"}}, "write_files": files, "runcmd": []any{[]string{"systemctl", "daemon-reload"}, []string{"systemctl", "start", "--no-block", "bootc-converter.service"}}}
	data, err := json.Marshal(cloud)
	if err != nil {
		return nil, state.ErrRecovery
	}
	name := state.Name("payload", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	return &corev1.Secret{ObjectMeta: vmMetadata(r, name, "payload"), Type: corev1.SecretTypeOpaque, Immutable: ptr(true), Data: map[string][]byte{"userdata": append([]byte("#cloud-config\n"), data...)}}, nil
}

// VM constructs an isolated disposable writer; source credentials are only Secret virtiofs.
func VM(r state.Record) (*unstructured.Unstructured, error) {
	if r.Attempt == nil || r.Attempt.VM == nil || r.Attempt.Scratch == nil || r.Attempt.VM.PayloadSecret == nil || r.Input == nil {
		return nil, state.ErrRecovery
	}
	v := r.Attempt.VM
	name := state.Name("worker", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	meta := vmMetadata(r, name, "worker")
	m, _ := json.Marshal(meta)
	var metadata map[string]any
	_ = json.Unmarshal(m, &metadata)
	disks := []any{map[string]any{"name": "root", "disk": map[string]any{"bus": "virtio"}, "bootOrder": int64(1)}, map[string]any{"name": "cloudinit", "disk": map[string]any{"bus": "virtio"}}, map[string]any{"name": "scratch", "disk": map[string]any{"bus": "virtio"}, "serial": "scratch-" + v.InvocationID[:8]}, map[string]any{"name": "output", "disk": map[string]any{"bus": "virtio"}, "serial": "output-" + v.InvocationID[:8]}}
	volumes := []any{map[string]any{"name": "root", "containerDisk": map[string]any{"image": v.Invocation.ApplianceImage}}, map[string]any{"name": "cloudinit", "cloudInitNoCloud": map[string]any{"secretRef": map[string]any{"name": v.PayloadSecret.Name}}}, map[string]any{"name": "scratch", "persistentVolumeClaim": map[string]any{"claimName": r.Attempt.Scratch.Name}}, map[string]any{"name": "output", "persistentVolumeClaim": map[string]any{"claimName": r.Prime.Name}}}
	devices := map[string]any{"disks": disks, "autoattachSerialConsole": true, "logSerialConsole": true, "autoattachPodInterface": true, "interfaces": []any{map[string]any{"name": "default", "masquerade": map[string]any{}}}}
	if r.Input.Credential.Mode != "anonymous" {
		secret := r.Input.Credential.Name
		if r.Input.Credential.Mode == "explicit" {
			if r.Attempt.CredentialCopy == nil {
				return nil, state.ErrRecovery
			}
			secret = r.Attempt.CredentialCopy.Name
		}
		devices["filesystems"] = []any{map[string]any{"name": "credentials", "virtiofs": map[string]any{}}}
		volumes = append(volumes, map[string]any{"name": "credentials", "secret": map[string]any{"secretName": secret}})
	}
	strategy := "Once"
	if v.StopRequestedAt != "" {
		strategy = "Halted"
	}
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": metadata, "spec": map[string]any{"runStrategy": strategy, "template": map[string]any{"metadata": map[string]any{"labels": metadata["labels"]}, "spec": map[string]any{"terminationGracePeriodSeconds": int64(60), "domain": map[string]any{"cpu": map[string]any{"cores": int64(4)}, "memory": map[string]any{"guest": "8Gi"}, "resources": map[string]any{"requests": map[string]any{"cpu": "2", "memory": "8Gi"}, "limits": map[string]any{"memory": "16Gi"}}, "devices": devices}, "networks": []any{map[string]any{"name": "default", "pod": map[string]any{}}}, "volumes": volumes}}}}}, nil
}

// Verifier creates a token-free restricted reader with no source credentials.
func Verifier(r state.Record) *corev1.Pod {
	v := r.Attempt.VM
	expected, _ := json.Marshal(r.VMExpectation())
	name := state.Name("verifier", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	pod := &corev1.Pod{ObjectMeta: vmMetadata(r, name, "verifier"), Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, ActiveDeadlineSeconds: ptr(int64(900)), ServiceAccountName: v.Invocation.ServiceAccount, AutomountServiceAccountToken: ptr(false), SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}}, Containers: []corev1.Container{{Name: "verifier", Image: v.Invocation.VerifierImage, Args: []string{"--expectation", string(expected)}, SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}, VolumeDevices: []corev1.VolumeDevice{{Name: "scratch", DevicePath: "/dev/scratch"}, {Name: "output", DevicePath: "/dev/output"}}, Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("64Mi")}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("128Mi")}}, TerminationMessagePath: "/dev/termination-log", TerminationMessagePolicy: corev1.TerminationMessageReadFile}}, Volumes: []corev1.Volume{{Name: "scratch", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Attempt.Scratch.Name, ReadOnly: true}}}, {Name: "output", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Prime.Name, ReadOnly: true}}}}}}
	pod.Annotations["openshift.io/required-scc"] = "restricted-v2"
	return pod
}

// ContainsVM compares the complete submitted shape while permitting API defaults.
// Security additions need separate runtime validation before ownership is accepted.
func ContainsVM(actual, expected any) bool {
	switch want := expected.(type) {
	case map[string]any:
		got, ok := actual.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range want {
			if !ContainsVM(got[k], v) {
				return false
			}
		}
		return true
	case []any:
		got, ok := actual.([]any)
		if !ok || len(got) != len(want) {
			return false
		}
		for i, v := range want {
			if !ContainsVM(got[i], v) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(actual, expected)
	}
}

// PayloadSecretMatches rejects secret replacement or credential-bearing additions.
func PayloadSecretMatches(actual, expected *corev1.Secret) bool {
	if actual.Name != expected.Name || actual.Namespace != expected.Namespace || len(actual.OwnerReferences) != 0 || actual.Immutable == nil || !*actual.Immutable || actual.Type != expected.Type || !reflect.DeepEqual(actual.Data, expected.Data) {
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
