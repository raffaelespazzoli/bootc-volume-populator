// Package storage defines versioned storage admission and frozen placement.
package storage

import (
	"math"
	"regexp"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

const (
	// SelectedNode is the scheduler/library placement witness, never user authority alone.
	SelectedNode             = "volume.kubernetes.io/selected-node"
	OutputBytes        int64 = 20 * 1024 * 1024 * 1024
	ScratchBytes       int64 = 40 * 1024 * 1024 * 1024
	RawBytes           int64 = 10 * 1024 * 1024 * 1024
	FilesystemOverhead int64 = 393216
	MeasuredSource           = "quay.io/raffaelespazzoli/bootc-populator-private-story14@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606"
	MeasuredBuilder          = "quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c"
	MeasuredAppliance        = "quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:fba63d5655ec9aaca97d85c5cd31c00f7dccb5b902bf892922f1a241802a7af8"
)

// Options configures new admissions only; disabled admission preserves recovery.
type Options struct {
	Enabled             bool
	ScratchClassUID     string
	ScratchClassName    string
	BlockClass          string
	FilesystemClass     string
	BlockWFFCClass      string
	FilesystemWFFCClass string
	AllowedProvisioners []string
	ScratchBytes        int64
}

// Failure is a bounded diagnostic, not an accepted storage invocation.
type Failure struct {
	Reason         string `json:"reason"`
	Volume         string `json:"volume,omitempty"`
	RequiredBytes  int64  `json:"requiredBytes,omitempty"`
	AvailableBytes int64  `json:"availableBytes,omitempty"`
}

// Profile freezes tooling/storage/placement. SizingVersion 2 plans each source in its guest.
type Profile struct {
	SizingVersion        int                         `json:"sizingVersion,omitempty"`
	ScratchClassUID      string                      `json:"scratchClassUid"`
	SourceDigest         string                      `json:"sourceDigest"`
	BuilderImage         string                      `json:"builderImage"`
	BuilderArchiveSHA256 string                      `json:"builderArchiveSHA256,omitempty"`
	OutputMode           corev1.PersistentVolumeMode `json:"outputMode"`
	OutputClass          string                      `json:"outputClass"`
	OutputClassUID       string                      `json:"outputClassUid"`
	BindingMode          storagev1.VolumeBindingMode `json:"bindingMode"`
	SelectedNode         string                      `json:"selectedNode,omitempty"`
	ScratchClass         string                      `json:"scratchClass"`
	AllowedProvisioners  []string                    `json:"allowedProvisioners,omitempty"`
	OutputBytes          int64                       `json:"outputBytes"`
	OutputDeviceBytes    int64                       `json:"outputDeviceBytes"`
	ScratchBytes         int64                       `json:"scratchBytes"`
	RawBytes             int64                       `json:"rawBytes"`
}

// Admission versions persisted semantics separately from the closed v2 outcome.
type Admission struct {
	Version int      `json:"version"`
	Profile *Profile `json:"profile,omitempty"`
	Failure *Failure `json:"failure,omitempty"`
}

func rejected(reason, volume string, required, available int64) *Admission {
	return &Admission{Version: 1, Failure: &Failure{reason, volume, required, available}}
}

func mode(p *corev1.PersistentVolumeClaim) corev1.PersistentVolumeMode {
	if p.Spec.VolumeMode == nil {
		return corev1.PersistentVolumeFilesystem
	}
	return *p.Spec.VolumeMode
}

// SharedOutputAccess admits claim+prime that share a single RWO or RWX mode.
func SharedOutputAccess(claim, prime *corev1.PersistentVolumeClaim) bool {
	if claim == nil || prime == nil || len(claim.Spec.AccessModes) != 1 || len(prime.Spec.AccessModes) != 1 {
		return false
	}
	if claim.Spec.AccessModes[0] != prime.Spec.AccessModes[0] {
		return false
	}
	m := claim.Spec.AccessModes[0]
	return m == corev1.ReadWriteOnce || m == corev1.ReadWriteMany
}

// ProvisionerAllowed treats an empty allowlist as any CSI provisioner.
func ProvisionerAllowed(provisioner string, allowlist []string) bool {
	if provisioner == "" {
		return false
	}
	if len(allowlist) == 0 {
		return true
	}
	for _, allowed := range allowlist {
		if allowed == provisioner {
			return true
		}
	}
	return false
}

// Select freezes either a valid policy or a durable failure before resource creation.
func Select(o Options, builder, appliance string, claim, prime *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) *Admission {
	if builder != MeasuredBuilder || appliance != MeasuredAppliance {
		return rejected("UnsupportedConfiguration", "", 0, 0)
	}
	return selectStorage(o, builder, claim, prime, sc)
}

// SelectAppliance admits only the separately versioned packaged runtime. Its
// image pin is frozen by record v3; legacy VM admission keeps its original pin.
func SelectAppliance(o Options, builder, archive, image string, claim, prime *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) *Admission {
	embedded := archive != ""
	if embedded && (builder != "" || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(archive)) || !embedded && builder != MeasuredBuilder || !regexp.MustCompile(`^quay\.io/[^\s@]+@sha256:[a-f0-9]{64}$`).MatchString(image) {
		return &Admission{Version: 2, Failure: &Failure{Reason: "UnsupportedConfiguration"}}
	}
	// selectStorage validates BuilderImage before the archive fingerprint is
	// attached; stage the measured pin only for that check, then replace it.
	admitBuilder := builder
	if embedded {
		admitBuilder = MeasuredBuilder
	}
	a := selectStorage(o, admitBuilder, claim, prime, sc)
	if embedded && a.Profile != nil {
		a.Profile.BuilderImage = ""
		a.Profile.BuilderArchiveSHA256 = archive
		if !a.Profile.Valid() || !a.Profile.ClaimsMatch(claim, prime, sc) {
			return &Admission{Version: 2, Failure: &Failure{Reason: "UnsupportedConfiguration"}}
		}
	}
	a.Version = 2
	return a
}

func selectStorage(o Options, builder string, claim, prime *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) *Admission {
	unsupported := func() *Admission { return rejected("UnsupportedConfiguration", "", 0, 0) }
	if o.ScratchClassUID == "" || o.ScratchClassName == "" || !o.Enabled || claim == nil || prime == nil || sc == nil || sc.VolumeBindingMode == nil || sc.UID == "" {
		return unsupported()
	}
	m := mode(claim)
	expected := ""
	switch *sc.VolumeBindingMode {
	case storagev1.VolumeBindingImmediate:
		if m == corev1.PersistentVolumeBlock {
			expected = o.BlockClass
		} else if m == corev1.PersistentVolumeFilesystem {
			expected = o.FilesystemClass
		}
	case storagev1.VolumeBindingWaitForFirstConsumer:
		if m == corev1.PersistentVolumeBlock {
			expected = o.BlockWFFCClass
		} else if m == corev1.PersistentVolumeFilesystem {
			expected = o.FilesystemWFFCClass
		}
	}
	if expected == "" || sc.Name != expected || len(sc.AllowedTopologies) > 0 || len(sc.MountOptions) > 0 || !ProvisionerAllowed(sc.Provisioner, o.AllowedProvisioners) {
		return unsupported()
	}
	if !SharedOutputAccess(claim, prime) {
		return unsupported()
	}
	for _, pvc := range []*corev1.PersistentVolumeClaim{claim, prime} {
		if mode(pvc) != m || pvc.Spec.StorageClassName == nil || *pvc.Spec.StorageClassName != expected {
			return unsupported()
		}
		q := pvc.Spec.Resources.Requests[corev1.ResourceStorage]
		if _, ok := Capacity(q); !ok {
			return unsupported()
		}
	}
	output, _ := Capacity(claim.Spec.Resources.Requests[corev1.ResourceStorage])
	if o.ScratchBytes < 1048576+34*512 || o.ScratchBytes%512 != 0 {
		return unsupported()
	}
	p := &Profile{SizingVersion: 2, ScratchClassUID: o.ScratchClassUID, BuilderImage: builder, OutputMode: m, OutputClass: expected, OutputClassUID: string(sc.UID), BindingMode: *sc.VolumeBindingMode, ScratchClass: o.ScratchClassName, AllowedProvisioners: append([]string(nil), o.AllowedProvisioners...), OutputBytes: output, ScratchBytes: o.ScratchBytes}
	if p.BindingMode == storagev1.VolumeBindingWaitForFirstConsumer {
		p.SelectedNode = claim.Annotations[SelectedNode]
	}
	if !p.Valid() || !p.ClaimsMatch(claim, prime, sc) {
		return unsupported()
	}
	return &Admission{Version: 2, Profile: p}
}

// Valid rejects unknown versions, partial policy and unbounded diagnostic data.
func (a *Admission) Valid() bool {
	if a == nil || (a.Version != 1 && a.Version != 2) || (a.Profile == nil) == (a.Failure == nil) {
		return false
	}
	if a.Profile != nil {
		return a.Profile.Valid() && (a.Version == 1 && a.Profile.SizingVersion == 0 || a.Version == 2 && a.Profile.SizingVersion == 2)
	}
	f := a.Failure
	if f.Reason == "UnsupportedConfiguration" {
		return f.Volume == "" && f.RequiredBytes == 0 && f.AvailableBytes == 0
	}
	return f.Reason == "InsufficientCapacity" && (f.Volume == "output" && f.RequiredBytes == OutputBytes || f.Volume == "scratch" && f.RequiredBytes == ScratchBytes) && f.AvailableBytes >= 0 && f.AvailableBytes < f.RequiredBytes
}

// Valid checks the serialized candidate independently of mutable defaults.
func (p *Profile) Valid() bool {
	name := regexp.MustCompile(`^[a-z0-9](?:[-a-z0-9.]*[a-z0-9])?$`)
	if p == nil || p.ScratchClassUID == "" || p.OutputClassUID == "" || len(p.OutputClass) > 253 || !name.MatchString(p.OutputClass) || len(p.ScratchClass) > 253 || !name.MatchString(p.ScratchClass) {
		return false
	}
	if p.BuilderArchiveSHA256 != "" {
		if p.BuilderImage != "" || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(p.BuilderArchiveSHA256) {
			return false
		}
	} else if p.BuilderImage != MeasuredBuilder {
		return false
	}
	if p.SizingVersion == 2 {
		if p.SourceDigest != "" || p.OutputBytes <= 0 || p.OutputBytes%512 != 0 || p.ScratchBytes < 1048576+34*512 || p.ScratchBytes%512 != 0 || p.RawBytes != 0 || p.OutputDeviceBytes != 0 {
			return false
		}
	} else if p.SizingVersion != 0 || p.SourceDigest != MeasuredSource || p.OutputBytes != OutputBytes || p.ScratchBytes != ScratchBytes || p.RawBytes != RawBytes {
		return false
	}
	want := OutputBytes
	switch p.OutputMode {
	case corev1.PersistentVolumeBlock:
	case corev1.PersistentVolumeFilesystem:
		want -= FilesystemOverhead
	default:
		return false
	}
	if p.SizingVersion == 0 && p.OutputDeviceBytes != want {
		return false
	}
	switch p.BindingMode {
	case storagev1.VolumeBindingImmediate:
		return p.SelectedNode == ""
	case storagev1.VolumeBindingWaitForFirstConsumer:
		return len(p.SelectedNode) <= 253 && name.MatchString(p.SelectedNode)
	default:
		return false
	}
}

// ClaimsMatch validates immutable policy and selected-node agreement at observation.
func (p *Profile) ClaimsMatch(claim, prime *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) bool {
	if !p.Valid() || claim == nil || prime == nil || sc == nil || sc.Name != p.OutputClass || string(sc.UID) != p.OutputClassUID || sc.VolumeBindingMode == nil || *sc.VolumeBindingMode != p.BindingMode || len(sc.AllowedTopologies) > 0 || len(sc.MountOptions) > 0 || !ProvisionerAllowed(sc.Provisioner, p.AllowedProvisioners) {
		return false
	}
	if !SharedOutputAccess(claim, prime) {
		return false
	}
	for _, c := range []*corev1.PersistentVolumeClaim{claim, prime} {
		if mode(c) != p.OutputMode || c.Spec.StorageClassName == nil || *c.Spec.StorageClassName != p.OutputClass || c.Annotations[SelectedNode] != p.SelectedNode {
			return false
		}
		q := c.Spec.Resources.Requests[corev1.ResourceStorage]
		if q.Cmp(*resource.NewQuantity(p.OutputBytes, resource.BinarySI)) != 0 {
			return false
		}
	}
	return true
}

// ScratchClassMatches rejects scratch backends that disagree with the frozen class
// name or Immediate binding policy. Provisioner allowlisting is separate.
func ScratchClassMatches(sc *storagev1.StorageClass, name string) bool {
	return sc != nil && name != "" && sc.Name == name && len(sc.AllowedTopologies) == 0 && len(sc.MountOptions) == 0 && sc.VolumeBindingMode != nil && *sc.VolumeBindingMode == storagev1.VolumeBindingImmediate
}

// Capacity accepts exact positive sector-aligned int64 bytes, rejecting overflow and fractional quantities.
func Capacity(q resource.Quantity) (int64, bool) {
	if q.Sign() <= 0 || q.Cmp(*resource.NewQuantity(math.MaxInt64, resource.BinarySI)) > 0 {
		return 0, false
	}
	n := q.Value()
	return n, n > 0 && n%512 == 0 && q.Cmp(*resource.NewQuantity(n, resource.BinarySI)) == 0
}
