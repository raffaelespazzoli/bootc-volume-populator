package storage

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func candidate(mode corev1.PersistentVolumeMode, binding storagev1.VolumeBindingMode) (Options, *corev1.PersistentVolumeClaim, *corev1.PersistentVolumeClaim, *storagev1.StorageClass) {
	o := Options{Enabled: true, ScratchClassUID: "scratch-class", FilesystemClass: "ontap-nas", BlockWFFCClass: "story15-ontap-san-wffc", FilesystemWFFCClass: "story15-ontap-nas-wffc", ScratchBytes: ScratchBytes}
	class := "ontap-san"
	if mode == corev1.PersistentVolumeFilesystem {
		class = o.FilesystemClass
	}
	if binding == storagev1.VolumeBindingWaitForFirstConsumer {
		class = o.BlockWFFCClass
		if mode == corev1.PersistentVolumeFilesystem {
			class = o.FilesystemWFFCClass
		}
	}
	claim := &corev1.PersistentVolumeClaim{Spec: corev1.PersistentVolumeClaimSpec{VolumeMode: &mode, StorageClassName: &class, AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("20Gi")}}}}
	if binding == storagev1.VolumeBindingWaitForFirstConsumer {
		claim.Annotations = map[string]string{SelectedNode: "node.example"}
	}
	sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: class, UID: "output-class"}, Provisioner: "csi.trident.netapp.io", VolumeBindingMode: &binding, Parameters: parameters(mode)}
	return o, claim, claim.DeepCopy(), sc
}

func TestCandidateMatrixAndFrozenPlacement(t *testing.T) {
	for _, mode := range []corev1.PersistentVolumeMode{corev1.PersistentVolumeBlock, corev1.PersistentVolumeFilesystem} {
		for _, binding := range []storagev1.VolumeBindingMode{storagev1.VolumeBindingImmediate, storagev1.VolumeBindingWaitForFirstConsumer} {
			o, c, p, sc := candidate(mode, binding)
			a := Select(o, MeasuredBuilder, MeasuredAppliance, c, p, sc)
			if !a.Valid() || a.Profile == nil {
				t.Fatalf("rejected %s/%s: %+v", mode, binding, a)
			}
			want := int64(0)
			if a.Profile.OutputDeviceBytes != want || a.Profile.OutputBytes != OutputBytes || a.Profile.ScratchClassUID != "scratch-class" {
				t.Fatal("geometry or class identity lost")
			}
			sc.UID = "replacement"
			if a.Profile.ClaimsMatch(c, p, sc) {
				t.Fatal("replaced storage class accepted")
			}
			if binding == storagev1.VolumeBindingWaitForFirstConsumer {
				sc.UID = "output-class"
				p.Annotations[SelectedNode] = "other"
				if a.Profile.ClaimsMatch(c, p, sc) {
					t.Fatal("placement contradiction accepted")
				}
			}
		}
	}
}

func TestAdmissionRejectsUnknownAndUndersizedInputs(t *testing.T) {
	for name, mutate := range map[string]func(*Options, *corev1.PersistentVolumeClaim, *corev1.PersistentVolumeClaim, *storagev1.StorageClass){
		"disabled": func(o *Options, c, p *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) {
			o.Enabled = false
		},
		"undersized-output": func(o *Options, c, p *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) {
			c.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("8Gi")
		},
		"undersized-scratch": func(o *Options, c, p *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) { o.ScratchBytes = 1 },
		"unmeasured-backend": func(o *Options, c, p *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) {
			sc.Parameters["backendType"] = "other"
		},
		"unsupported-access": func(o *Options, c, p *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) {
			c.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
		},
		"unknown-capacity": func(o *Options, c, p *corev1.PersistentVolumeClaim, sc *storagev1.StorageClass) {
			c.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("30Gi")
		},
	} {
		t.Run(name, func(t *testing.T) {
			o, c, p, sc := candidate(corev1.PersistentVolumeFilesystem, storagev1.VolumeBindingImmediate)
			mutate(&o, c, p, sc)
			a := Select(o, MeasuredBuilder, MeasuredAppliance, c, p, sc)
			if !a.Valid() || a.Failure == nil {
				t.Fatal("unsafe admission")
			}

		})
	}
}

func TestSelectApplianceEmbeddedArchive(t *testing.T) {
	o, c, p, sc := candidate(corev1.PersistentVolumeBlock, storagev1.VolumeBindingImmediate)
	archive := "0976bc79d378401586c1e9cd529948605920856bf278ee32f8ce68d4c9e59a07"
	image := "quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:ae1172aade4c62d2210aa0a587e4e929a83e061f24b6c254289641e816c8c571"
	a := SelectAppliance(o, "", archive, image, c, p, sc)
	if !a.Valid() || a.Version != 2 || a.Profile == nil || a.Profile.BuilderImage != "" || a.Profile.BuilderArchiveSHA256 != archive {
		t.Fatalf("embedded archive rejected: %+v", a)
	}
	if SelectAppliance(o, MeasuredBuilder, archive, image, c, p, sc).Failure == nil {
		t.Fatal("builder+archive both set accepted")
	}
	if SelectAppliance(o, "", "not-a-hash", image, c, p, sc).Failure == nil {
		t.Fatal("invalid archive accepted")
	}
}

func TestDynamicRequestCapacities(t *testing.T) {
	for _, size := range []string{"8Gi", "12Gi", "20Gi", "30Gi", "100Gi"} {
		o, c, p, sc := candidate(corev1.PersistentVolumeBlock, storagev1.VolumeBindingImmediate)
		o.ScratchBytes = 12 << 30
		c.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse(size)
		p.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse(size)
		a := Select(o, MeasuredBuilder, MeasuredAppliance, c, p, sc)
		if !a.Valid() || a.Version != 2 || a.Profile == nil || a.Profile.RawBytes != 0 || a.Profile.OutputDeviceBytes != 0 || a.Profile.ScratchBytes != 12<<30 {
			t.Fatalf("size %s rejected: %+v", size, a)
		}
	}
	for _, size := range []string{"0", "-1Gi", "513", "0.1", "9223372036854775808"} {
		if _, ok := Capacity(resource.MustParse(size)); ok {
			t.Fatalf("unsafe capacity %s", size)
		}
	}
}
