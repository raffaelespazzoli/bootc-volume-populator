package provider

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func measuredFixture(t *testing.T) (*Provider, state.Record, *storagev1.StorageClass, *corev1.PersistentVolumeClaim, *corev1.PersistentVolumeClaim) {
	t.Helper()
	mode := corev1.PersistentVolumeFilesystem
	binding := storagev1.VolumeBindingWaitForFirstConsumer
	immediate := storagev1.VolumeBindingImmediate
	class := "story15-fs-wffc"
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "claim", Namespace: "tenant", UID: "claim-uid", Annotations: map[string]string{storage.SelectedNode: "node.example"}}, Spec: corev1.PersistentVolumeClaimSpec{VolumeMode: &mode, StorageClassName: &class, AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("20Gi")}}}}
	prime := claim.DeepCopy()
	prime.Name = "prime"
	prime.Namespace = "control"
	prime.UID = "prime-uid"
	prime.Spec.VolumeName = "prime-pv"
	sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: class, UID: "output-sc"}, VolumeBindingMode: &binding, Provisioner: "csi.trident.netapp.io", Parameters: map[string]string{"backendType": "ontap-nas", "clones": "true", "provisioningType": "thin", "snapshots": "true"}}
	scratchClass := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "ontap-san", UID: "scratch-sc"}, VolumeBindingMode: &immediate, Provisioner: "csi.trident.netapp.io", Parameters: map[string]string{"backendType": "ontap-san", "clones": "true", "provisioningType": "thin", "snapshots": "true", "fsType": "xfs"}}
	options := storage.Options{Enabled: true, ScratchClassUID: "scratch-sc", ScratchClassName: "ontap-san", FilesystemWFFCClass: class, ScratchBytes: storage.ScratchBytes}
	admission := storage.Select(options, storage.MeasuredBuilder, storage.MeasuredAppliance, claim, prime, sc)
	// Retained storage-v1 fixture: new admission is exercised separately.
	admission.Version = 1
	admission.Profile.SizingVersion = 0
	admission.Profile.SourceDigest = storage.MeasuredSource
	admission.Profile.RawBytes = storage.RawBytes
	admission.Profile.OutputDeviceBytes = storage.OutputBytes - storage.FilesystemOverhead
	if admission.Profile == nil {
		t.Fatal("fixture policy rejected")
	}
	r := state.New(installation, identity(claim), identity(prime))
	if err := r.Reserve(); err != nil {
		t.Fatal(err)
	}
	r.SchemaVersion = 2
	r.Input = &state.Input{Source: state.Identity{Namespace: "tenant", Name: "source", UID: "source-uid"}, Image: storage.MeasuredSource, ResolvedDigest: storage.MeasuredSource, Credential: state.Credential{Mode: "anonymous"}}
	r.Attempt.VM = &state.VMRuntime{InvocationID: "12345678-1234-1234-1234-123456789abc", Invocation: state.VMInvocation{Storage: admission, ApplianceImage: storage.MeasuredAppliance, BuilderImage: storage.MeasuredBuilder, VerifierImage: storage.MeasuredBuilder, PayloadSHA256: strings.Repeat("b", 64), ServiceAccount: "worker", StorageClass: class, OutputBytes: storage.OutputBytes, ScratchBytes: storage.ScratchBytes, ArtifactBytes: storage.RawBytes, DeadlineSeconds: 3600}}
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "prime-pv", UID: "pv-uid"}, Spec: corev1.PersistentVolumeSpec{StorageClassName: class, VolumeMode: &mode, Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("20Gi")}, PersistentVolumeSource: corev1.PersistentVolumeSource{CSI: &corev1.CSIPersistentVolumeSource{Driver: "csi.trident.netapp.io"}}, ClaimRef: &corev1.ObjectReference{Name: prime.Name, Namespace: prime.Namespace, UID: prime.UID}}}
	p := &Provider{Store: state.Store{Namespace: "control", InstallationID: installation}, StorageClass: "changed-default", Candidate: &options}
	scratch := p.scratch(r)
	scratch.UID = "scratch-uid"
	id := identity(scratch)
	r.Attempt.Scratch = &id
	p.Client = fake.NewClientset(claim, prime, sc, scratchClass, pv, scratch)
	p.Store.Client = p.Client
	return p, r, sc, claim, prime
}

func TestMeasuredRecoveryDoesNotWaitForScratchBindingOrReadNewDefaults(t *testing.T) {
	p, r, sc, claim, prime := measuredFixture(t)
	p.Candidate = &storage.Options{Enabled: true, ScratchClassUID: "changed", ScratchBytes: 1, AllowedProvisioners: []string{"csi.mutated.io"}}
	if err := p.checkMeasuredStorage(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if !p.storageAllowed(claim, prime, machinery.PopulatorParams{StorageClass: sc}, r) {
		t.Fatal("mutable defaults changed accepted policy")
	}
	scratch := p.scratch(r)
	if *scratch.Spec.StorageClassName != "ontap-san" || scratch.Annotations[storage.SelectedNode] != "node.example" {
		t.Fatal("frozen scratch placement lost")
	}
	if !placementMatches(r, "node.example") || placementMatches(r, "different-node") {
		t.Fatal("node contradiction not enforced")
	}
}

func TestMeasuredAdmissionAcceptsNonTridentRWXAndRejectsAllowlist(t *testing.T) {
	p, r, sc, claim, prime := measuredFixture(t)
	ctx := context.Background()
	profile := r.StorageAdmission().Profile
	profile.AllowedProvisioners = nil
	sc.Provisioner = "csi.example.io"
	if _, err := p.Client.StorageV1().StorageClasses().Update(ctx, sc, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	scratchClass, err := p.Client.StorageV1().StorageClasses().Get(ctx, "ontap-san", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	scratchClass.Provisioner = "csi.example.io"
	if _, err = p.Client.StorageV1().StorageClasses().Update(ctx, scratchClass, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	pv, err := p.Client.CoreV1().PersistentVolumes().Get(ctx, "prime-pv", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pv.Spec.CSI.Driver = "csi.example.io"
	if _, err = p.Client.CoreV1().PersistentVolumes().Update(ctx, pv, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	claim.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
	prime.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
	if _, err = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(ctx, claim, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Client.CoreV1().PersistentVolumeClaims(prime.Namespace).Update(ctx, prime, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	p.Candidate = &storage.Options{Enabled: true, AllowedProvisioners: []string{"csi.forbidden.io"}}
	if err := p.checkMeasuredStorage(ctx, r); err != nil || !p.storageAllowed(claim, prime, machinery.PopulatorParams{StorageClass: sc}, r) {
		t.Fatal("non-Trident RWX rejected via live options")
	}
	profile.AllowedProvisioners = []string{"csi.allowed.io"}
	if err := p.checkMeasuredStorage(ctx, r); err != state.ErrRecovery {
		t.Fatalf("frozen allowlist ignored: %v", err)
	}
	if p.storageAllowed(claim, prime, machinery.PopulatorParams{StorageClass: sc}, r) {
		t.Fatal("ClaimsMatch ignored frozen allowlist")
	}
}

func TestMeasuredRecoveryRejectsReplacedScratchClass(t *testing.T) {
	p, r, _, _, _ := measuredFixture(t)
	ctx := context.Background()
	sc, err := p.Client.StorageV1().StorageClasses().Get(ctx, "ontap-san", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sc.UID = "replacement"
	_, _ = p.Client.StorageV1().StorageClasses().Update(ctx, sc, metav1.UpdateOptions{})
	if err := p.checkMeasuredStorage(ctx, r); err != state.ErrRecovery {
		t.Fatalf("replacement accepted: %v", err)
	}
}

func TestRetainedSchema2IsNotDriven(t *testing.T) {
	p, r, sc, claim, prime := measuredFixture(t)
	ctx := context.Background()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: state.Name("request", installation, r.Request.Namespace, r.Request.UID, 0), Namespace: "control", UID: "record-uid", Labels: map[string]string{state.Prefix + "installation-id": installation, state.Prefix + "request-uid": r.Request.UID, state.Prefix + "component": "request-state"}}, Data: map[string]string{"request.json": string(data)}}
	if prime.Annotations == nil {
		prime.Annotations = map[string]string{}
	}
	prime.Annotations[state.Prefix+"request-record-uid"] = "record-uid"
	client := fake.NewClientset(claim, prime, cm)
	p.Client = client
	p.Store.Client = client
	input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: "tenant", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: storage.MeasuredSource}}
	obj, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(&input)
	params := machinery.PopulatorParams{Pvc: claim, PvcPrime: prime, StorageClass: sc, Unstructured: &unstructured.Unstructured{Object: obj}}
	if err = p.Populate(ctx, params); !errors.Is(err, state.ErrRecovery) {
		t.Fatal(err)
	}
	if _, err = p.Complete(ctx, params); !errors.Is(err, state.ErrRecovery) {
		t.Fatal(err)
	}
	if err = p.Cleanup(ctx, params); !errors.Is(err, state.ErrRecovery) {
		t.Fatal(err)
	}
	got, err := p.Client.CoreV1().PersistentVolumeClaims(prime.Namespace).Get(ctx, prime.Name, metav1.GetOptions{})
	if err != nil || got.UID != prime.UID {
		t.Fatal("retained output removed", err)
	}
	_, loaded, err := p.Store.Load(ctx, r.Request)
	if err != nil || loaded.SchemaVersion != 2 || loaded.Attempt == nil || loaded.Attempt.VM == nil || loaded.Attempt.VM.InvocationID != r.Attempt.VM.InvocationID {
		t.Fatal("schema 2 record changed", err)
	}
	for _, action := range client.Actions() {
		if action.GetVerb() == "create" && (action.GetResource().Resource == "secrets" || action.GetResource().Resource == "pods" || action.GetResource().Resource == "persistentvolumeclaims" || action.GetResource().Resource == "virtualmachines") {
			t.Fatal("schema 2 created a writer")
		}
	}
}

// bindMeasuredScratch supplies a bound scratch PV alongside the bound prime.
func bindMeasuredScratch(t *testing.T, p *Provider, r state.Record) {
	t.Helper()
	ctx := context.Background()
	scratch, err := p.Client.CoreV1().PersistentVolumeClaims(r.Attempt.Scratch.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	scratch.Spec.VolumeName = "scratch-pv"
	if _, err = p.Client.CoreV1().PersistentVolumeClaims(scratch.Namespace).Update(ctx, scratch, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	mode := corev1.PersistentVolumeBlock
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "scratch-pv", UID: "scratch-pv-uid"}, Spec: corev1.PersistentVolumeSpec{
		StorageClassName: "ontap-san", VolumeMode: &mode, Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("40Gi")},
		PersistentVolumeSource: corev1.PersistentVolumeSource{CSI: &corev1.CSIPersistentVolumeSource{Driver: "csi.trident.netapp.io"}},
		ClaimRef:               &corev1.ObjectReference{Namespace: scratch.Namespace, Name: scratch.Name, UID: scratch.UID}}}
	if _, err = p.Client.CoreV1().PersistentVolumes().Create(ctx, pv, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestMeasuredReadErrorsPreserveStateAndRecover(t *testing.T) {
	for _, target := range []string{"original", "prime", "scratch", "output-class", "scratch-class", "prime-pv", "scratch-pv"} {
		t.Run(target, func(t *testing.T) {
			p, r, sc, claim, prime := measuredFixture(t)
			bindMeasuredScratch(t, p, r)
			names := map[string]string{"original": claim.Name, "prime": prime.Name, "scratch": r.Attempt.Scratch.Name, "output-class": sc.Name, "scratch-class": "ontap-san", "prime-pv": "prime-pv", "scratch-pv": "scratch-pv"}
			resources := map[string]string{"original": "persistentvolumeclaims", "prime": "persistentvolumeclaims", "scratch": "persistentvolumeclaims", "output-class": "storageclasses", "scratch-class": "storageclasses", "prime-pv": "persistentvolumes", "scratch-pv": "persistentvolumes"}
			client := p.Client.(*fake.Clientset)
			transient := errors.New("transient read")
			failing := true
			client.PrependReactor("get", resources[target], func(a ktesting.Action) (bool, runtime.Object, error) {
				if failing && a.(ktesting.GetAction).GetName() == names[target] {
					return true, nil, transient
				}
				return false, nil, nil
			})
			before, _ := json.Marshal(r)
			client.ClearActions()
			if err := p.checkMeasuredStorage(context.Background(), r); !errors.Is(err, transient) {
				t.Fatalf("read failure: %v", err)
			}
			failing = false
			if err := p.checkMeasuredStorage(context.Background(), r); err != nil {
				t.Fatalf("recovery: %v", err)
			}
			after, _ := json.Marshal(r)
			if string(before) != string(after) {
				t.Fatal("attempt or budget mutated")
			}
			for _, action := range client.Actions() {
				if action.GetVerb() != "get" {
					t.Fatalf("resource mutated: %s", action.GetVerb())
				}
			}
		})
	}
}

func TestMeasuredBoundPVRejectsTopologyAndMountOptions(t *testing.T) {
	for _, name := range []string{"prime-pv", "scratch-pv"} {
		for _, fault := range []string{"affinity", "mount-options"} {
			t.Run(name+"/"+fault, func(t *testing.T) {
				p, r, _, _, _ := measuredFixture(t)
				bindMeasuredScratch(t, p, r)
				ctx := context.Background()
				pv, _ := p.Client.CoreV1().PersistentVolumes().Get(ctx, name, metav1.GetOptions{})
				if fault == "affinity" {
					pv.Spec.NodeAffinity = &corev1.VolumeNodeAffinity{Required: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: []corev1.NodeSelectorRequirement{{Key: "node", Operator: corev1.NodeSelectorOpIn, Values: []string{"one"}}}}}}}
				} else {
					pv.Spec.MountOptions = []string{"ro"}
				}
				_, _ = p.Client.CoreV1().PersistentVolumes().Update(ctx, pv, metav1.UpdateOptions{})
				if err := p.checkMeasuredStorage(ctx, r); err != state.ErrRecovery {
					t.Fatalf("contradiction accepted: %v", err)
				}
			})
		}
	}
}

func TestMeasuredBlockPVRequiresExactCapacity(t *testing.T) {
	for _, which := range []string{"prime", "scratch"} {
		t.Run(which, func(t *testing.T) {
			p, r, _, _, prime := measuredFixture(t)
			bindMeasuredScratch(t, p, r)
			ctx := context.Background()
			claim := prime
			bytes := storage.OutputBytes
			if which == "scratch" {
				claim, _ = p.Client.CoreV1().PersistentVolumeClaims(r.Attempt.Scratch.Namespace).Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{})
				bytes = storage.ScratchBytes
			}
			pv, _ := p.Client.CoreV1().PersistentVolumes().Get(ctx, claim.Spec.VolumeName, metav1.GetOptions{})
			mode := corev1.PersistentVolumeBlock
			pv.Spec.VolumeMode = &mode
			for _, extra := range []int64{0, 512, -512} {
				pv.Spec.Capacity[corev1.ResourceStorage] = *resource.NewQuantity(bytes+extra, resource.BinarySI)
				_, _ = p.Client.CoreV1().PersistentVolumes().Update(ctx, pv, metav1.UpdateOptions{})
				err := p.measuredPV(ctx, claim, bytes, mode, nil)
				dynamicErr := p.measuredPV(ctx, claim, bytes, mode, nil, true)
				if extra >= 0 && dynamicErr != nil || extra < 0 && dynamicErr != state.ErrRecovery {
					t.Fatalf("dynamic delta %d: %v", extra, dynamicErr)
				}
				if extra == 0 && err != nil || extra != 0 && err != state.ErrRecovery {
					t.Fatalf("delta %d: %v", extra, err)
				}
			}
		})
	}
}

func TestScratchRenderingUsesFrozenDynamicRequest(t *testing.T) {
	p, r, _, _, _ := measuredFixture(t)
	r.Attempt.VM.Invocation.ScratchBytes = 12 << 30
	r.Attempt.VM.Invocation.Storage.Profile.ScratchBytes = 12 << 30
	claim := p.scratch(r)
	q := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	if q.Value() != 12<<30 {
		t.Fatal("scratch default replaced frozen request")
	}
	p.Candidate.ScratchBytes = 60 << 30
	if !p.scratchMatches(claim, p.scratch(r)) {
		t.Fatal("mutable default changed recovery")
	}
}
