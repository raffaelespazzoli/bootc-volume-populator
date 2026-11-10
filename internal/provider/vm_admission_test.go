package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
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

func TestVMFreshAdmissionStoragePolicy(t *testing.T) {
	for _, name := range []string{"valid", "filesystem", "nil-mode", "prime-filesystem", "rwx", "multiple-access", "prime-rwx", "small", "large", "prime-small", "class", "wait-for-consumer", "nil-binding"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"schemaVersion":2}`) }))
			defer server.Close()
			image := strings.TrimPrefix(server.URL, "http://") + "/source:v1"
			mode := corev1.PersistentVolumeBlock
			class := "ontap-san"
			binding := storagev1.VolumeBindingImmediate
			claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "claim", Namespace: "tenant", UID: "claim-uid"}, Spec: corev1.PersistentVolumeClaimSpec{VolumeMode: &mode, StorageClassName: &class, AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("20Gi")}}}}
			prime := claim.DeepCopy()
			prime.Namespace = "control"
			prime.Name = "prime"
			prime.UID = "prime-uid"
			sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: class}, VolumeBindingMode: &binding}
			switch name {
			case "filesystem":
				m := corev1.PersistentVolumeFilesystem
				claim.Spec.VolumeMode = &m
			case "nil-mode":
				claim.Spec.VolumeMode = nil
			case "prime-filesystem":
				m := corev1.PersistentVolumeFilesystem
				prime.Spec.VolumeMode = &m
			case "rwx":
				claim.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
			case "multiple-access":
				claim.Spec.AccessModes = append(claim.Spec.AccessModes, corev1.ReadOnlyMany)
			case "prime-rwx":
				prime.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
			case "small":
				claim.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("10Gi")
			case "large":
				claim.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("30Gi")
			case "prime-small":
				prime.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("10Gi")
			case "class":
				other := "other"
				claim.Spec.StorageClassName = &other
			case "wait-for-consumer":
				b := storagev1.VolumeBindingWaitForFirstConsumer
				sc.VolumeBindingMode = &b
			case "nil-binding":
				sc.VolumeBindingMode = nil
			}
			client := fake.NewClientset(claim, prime)
			client.PrependReactor("create", "*", func(a ktesting.Action) (bool, runtime.Object, error) {
				obj := a.(ktesting.CreateAction).GetObject()
				m := obj.(metav1.Object)
				m.SetUID("created-uid")
				if m.GetName() == "" {
					m.SetName("event")
				}
				return false, nil, nil
			})
			dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{worker.VMResource: "VirtualMachineList", worker.VMIResource: "VirtualMachineInstanceList"})
			dyn.PrependReactor("create", "virtualmachines", func(a ktesting.Action) (bool, runtime.Object, error) {
				a.(ktesting.CreateAction).GetObject().(*unstructured.Unstructured).SetUID("vm-uid")
				return false, nil, nil
			})
			pin := "quay.io/example/image@sha256:" + strings.Repeat("a", 64)
			p := &Provider{Client: client, Store: state.Store{Client: client, Namespace: "control", InstallationID: installation}, StorageClass: class, Resolver: source.Resolver{AllowedImage: image, Insecure: true}, VMClient: dyn, VMConfig: &state.VMInvocation{ApplianceImage: pin, BuilderImage: pin, VerifierImage: pin, PayloadSHA256: worker.PayloadSHA256(), ServiceAccount: "worker", StorageClass: class, ScratchBytes: 40 << 30, OutputBytes: 20 << 30, ArtifactBytes: 10 << 30, DeadlineSeconds: 3600}}
			input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: "tenant", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: image}}
			obj, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(&input)
			err := p.Populate(ctx, machinery.PopulatorParams{Pvc: claim, PvcPrime: prime, StorageClass: sc, Unstructured: &unstructured.Unstructured{Object: obj}})
			_, r, loadErr := p.Store.Load(ctx, identity(claim))
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if name == "valid" {
				if err != nil || r.Attempt.Worker == nil || r.Attempt.Scratch == nil || r.SchemaVersion != 2 {
					t.Fatalf("valid admission failed: %v %+v", err, r)
				}
				return
			}
			if err == nil || err.Error() != "UnsupportedConfiguration" || r.Reason != "UnsupportedConfiguration" || r.Attempt.Worker != nil || r.Attempt.Scratch != nil {
				t.Fatalf("unsupported admission: %v %+v", err, r)
			}
			for _, a := range client.Actions() {
				if a.GetVerb() == "create" && (a.GetResource().Resource == "pods" || a.GetResource().Resource == "secrets" || a.GetResource().Resource == "persistentvolumeclaims") {
					t.Fatal("unsupported policy launched resource", a)
				}
			}
			for _, a := range dyn.Actions() {
				if a.GetVerb() == "create" {
					t.Fatal("unsupported policy launched VM")
				}
			}
		})
	}
}
