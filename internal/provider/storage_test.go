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
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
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
	options := storage.Options{Enabled: true, ScratchClassUID: "scratch-sc", FilesystemWFFCClass: class, ScratchBytes: storage.ScratchBytes}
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
	r.Attempt.VM = &state.VMRuntime{InvocationID: "12345678-1234-1234-1234-123456789abc", Invocation: state.VMInvocation{Storage: admission, ApplianceImage: storage.MeasuredAppliance, BuilderImage: storage.MeasuredBuilder, VerifierImage: storage.MeasuredBuilder, PayloadSHA256: worker.PayloadSHA256(), ServiceAccount: "worker", StorageClass: class, OutputBytes: storage.OutputBytes, ScratchBytes: storage.ScratchBytes, ArtifactBytes: storage.RawBytes, DeadlineSeconds: 3600}}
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
	p.Candidate = &storage.Options{Enabled: true, ScratchClassUID: "changed", ScratchBytes: 1}
	p.VMConfig = &state.VMInvocation{StorageClass: "changed", ScratchBytes: 1}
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

func TestMeasuredCapacityFailurePersistsWithoutLaunchingResources(t *testing.T) {
	for _, which := range []string{"output", "scratch", "unavailable"} {
		t.Run(which, func(t *testing.T) {
			p, _, sc, claim, prime := measuredFixture(t)
			ctx := context.Background()
			prime.Spec.VolumeName = ""
			if which == "output" {
				claim.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("8Gi")
			}
			if which == "scratch" {
				p.Candidate.ScratchBytes = 1
			}
			if which == "unavailable" {
				p.Candidate.Enabled = false
			}
			client := fake.NewClientset(claim, prime)
			client.PrependReactor("create", "*", func(a ktesting.Action) (bool, runtime.Object, error) {
				m := a.(ktesting.CreateAction).GetObject().(metav1.Object)
				m.SetUID("created-uid")
				if m.GetName() == "" {
					m.SetName("event")
				}
				return false, nil, nil
			})
			p.Client = client
			p.Store.Client = client
			p.VMClient = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{worker.VMResource: "VirtualMachineList", worker.VMIResource: "VirtualMachineInstanceList"})
			p.VMConfig = &state.VMInvocation{ApplianceImage: storage.MeasuredAppliance, BuilderImage: storage.MeasuredBuilder, VerifierImage: storage.MeasuredBuilder, PayloadSHA256: worker.PayloadSHA256(), ServiceAccount: "worker", StorageClass: "ontap-san", OutputBytes: storage.OutputBytes, ScratchBytes: storage.ScratchBytes, ArtifactBytes: storage.RawBytes, DeadlineSeconds: 3600}
			input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: "tenant", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: storage.MeasuredSource}}
			obj, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(&input)
			params := machinery.PopulatorParams{Pvc: claim, PvcPrime: prime, StorageClass: sc, Unstructured: &unstructured.Unstructured{Object: obj}}
			if err := p.Populate(ctx, params); err == nil {
				t.Fatal("capacity failure accepted")
			}
			_, r, err := p.Store.Load(ctx, identity(claim))
			if err != nil {
				t.Fatal(err)
			}
			if r.Cycle.AttemptsStarted != 1 || r.Attempt.Worker != nil || r.Attempt.Scratch != nil || r.Attempt.VM.Invocation.Storage.Failure == nil {
				t.Fatal("rejection lost authority or budget")
			}
			if strings.Contains(populationMessage(r), "requiredBytes=") {
				t.Fatal("unjustified required capacity inferred")
			}
			p.Candidate = nil
			_ = p.Populate(ctx, params)
			_, again, err := p.Store.Load(ctx, identity(claim))
			if err != nil || again.Cycle.AttemptsStarted != 1 {
				t.Fatal("rejection restarted")
			}
			for _, action := range client.Actions() {
				if action.GetVerb() == "create" && (action.GetResource().Resource == "secrets" || action.GetResource().Resource == "pods" || action.GetResource().Resource == "persistentvolumeclaims") {
					t.Fatal("rejected request created worker resources")
				}
			}
		})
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
				err := p.measuredPV(ctx, claim, bytes, mode)
				dynamicErr := p.measuredPV(ctx, claim, bytes, mode, true)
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
