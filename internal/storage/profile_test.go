package storage

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func claimPair(mode corev1.PersistentVolumeMode, class string, binding storagev1.VolumeBindingMode, bytes string) (*corev1.PersistentVolumeClaim, *corev1.PersistentVolumeClaim, *storagev1.StorageClass) {
	claim := &corev1.PersistentVolumeClaim{Spec: corev1.PersistentVolumeClaimSpec{VolumeMode: &mode, StorageClassName: &class, AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(bytes)}}}}
	if binding == storagev1.VolumeBindingWaitForFirstConsumer {
		claim.Annotations = map[string]string{SelectedNode: "node.example"}
	}
	sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: class, UID: "output-class"}, Provisioner: "csi.trident.netapp.io", VolumeBindingMode: &binding}
	return claim, claim.DeepCopy(), sc
}

func sizingProfile(mode corev1.PersistentVolumeMode, binding storagev1.VolumeBindingMode, class string) *Profile {
	p := &Profile{
		SizingVersion: 2, ScratchClassUID: "scratch-class", BuilderImage: MeasuredBuilder,
		OutputMode: mode, OutputClass: class, OutputClassUID: "output-class", BindingMode: binding,
		ScratchClass: "ontap-san", OutputBytes: OutputBytes, ScratchBytes: ScratchBytes,
	}
	if binding == storagev1.VolumeBindingWaitForFirstConsumer {
		p.SelectedNode = "node.example"
	}
	return p
}

func TestSharedOutputAccess(t *testing.T) {
	block := corev1.PersistentVolumeBlock
	c, p, _ := claimPair(block, "ontap-san", storagev1.VolumeBindingImmediate, "20Gi")
	if !SharedOutputAccess(c, p) {
		t.Fatal("matching RWO rejected")
	}
	c.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
	p.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
	if !SharedOutputAccess(c, p) {
		t.Fatal("matching RWX rejected")
	}
	p.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}
	if SharedOutputAccess(c, p) {
		t.Fatal("mismatched access accepted")
	}
}

func TestProvisionerAllowedAndScratchClass(t *testing.T) {
	if ProvisionerAllowed("", nil) || !ProvisionerAllowed("csi.example.io", nil) {
		t.Fatal("empty allowlist semantics")
	}
	if ProvisionerAllowed("csi.other.io", []string{"csi.allowed.io"}) || !ProvisionerAllowed("csi.allowed.io", []string{"csi.allowed.io"}) {
		t.Fatal("allowlist mismatch")
	}
	immediate := storagev1.VolumeBindingImmediate
	sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "ontap-san"}, VolumeBindingMode: &immediate}
	if !ScratchClassMatches(sc, "ontap-san") || ScratchClassMatches(sc, "other") {
		t.Fatal("scratch class match")
	}
}

func TestClaimsMatchFrozenPlacement(t *testing.T) {
	for _, mode := range []corev1.PersistentVolumeMode{corev1.PersistentVolumeBlock, corev1.PersistentVolumeFilesystem} {
		for _, binding := range []storagev1.VolumeBindingMode{storagev1.VolumeBindingImmediate, storagev1.VolumeBindingWaitForFirstConsumer} {
			class := "ontap-san"
			if mode == corev1.PersistentVolumeFilesystem {
				class = "ontap-nas"
			}
			if binding == storagev1.VolumeBindingWaitForFirstConsumer {
				class = "story15-ontap-san-wffc"
				if mode == corev1.PersistentVolumeFilesystem {
					class = "story15-ontap-nas-wffc"
				}
			}
			c, p, sc := claimPair(mode, class, binding, "20Gi")
			profile := sizingProfile(mode, binding, class)
			a := &Admission{Version: 2, Profile: profile}
			if !a.Valid() || !profile.ClaimsMatch(c, p, sc) {
				t.Fatalf("rejected %s/%s", mode, binding)
			}
			sc.UID = "replacement"
			if profile.ClaimsMatch(c, p, sc) {
				t.Fatal("replaced storage class accepted")
			}
			if binding == storagev1.VolumeBindingWaitForFirstConsumer {
				sc.UID = "output-class"
				p.Annotations[SelectedNode] = "other"
				if profile.ClaimsMatch(c, p, sc) {
					t.Fatal("placement contradiction accepted")
				}
			}
		}
	}
}

func TestAdmissionValidFailures(t *testing.T) {
	ok := &Admission{Version: 2, Failure: &Failure{Reason: "UnsupportedConfiguration"}}
	if !ok.Valid() {
		t.Fatal("unsupported failure rejected")
	}
	bad := &Admission{Version: 2, Failure: &Failure{Reason: "UnsupportedConfiguration", Volume: "output"}}
	if bad.Valid() {
		t.Fatal("noisy unsupported failure accepted")
	}
	embedded := sizingProfile(corev1.PersistentVolumeBlock, storagev1.VolumeBindingImmediate, "ontap-san")
	embedded.BuilderImage = ""
	embedded.BuilderArchiveSHA256 = "0976bc79d378401586c1e9cd529948605920856bf278ee32f8ce68d4c9e59a07"
	if !(&Admission{Version: 2, Profile: embedded}).Valid() {
		t.Fatal("embedded archive profile rejected")
	}
}
