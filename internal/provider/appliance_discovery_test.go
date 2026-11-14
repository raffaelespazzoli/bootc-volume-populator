package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	discoveryfake "k8s.io/client-go/discovery/fake"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestApplianceOptionalKubeVirtExclusivity(t *testing.T) {
	for _, tc := range []struct {
		name           string
		resources      []string
		version        string
		discoveryError error
		groupError     error
		listError      error
		competing      string
		terminal       bool
		wantError      bool
		wantList       bool
	}{
		{name: "group absent"},
		{name: "VMI CRD absent VM CRD present", resources: []string{"virtualmachines"}},
		{name: "VMI present VM CRD absent", resources: []string{"virtualmachineinstances"}, wantList: true},
		{name: "competing output VMI", resources: []string{"virtualmachineinstances"}, competing: "output", wantError: true, wantList: true},
		{name: "competing scratch VMI", resources: []string{"virtualmachineinstances"}, competing: "scratch", wantError: true, wantList: true},
		{name: "terminal VMI", resources: []string{"virtualmachineinstances"}, competing: "output", terminal: true, wantList: true},
		{name: "Pod remains checked without KubeVirt", competing: "pod", wantError: true},
		{name: "group discovery forbidden", groupError: apierrors.NewForbidden(schema.GroupResource{Group: "kubevirt.io"}, "", errors.New("denied")), wantError: true},
		{name: "resource discovery unavailable", resources: []string{"virtualmachineinstances"}, discoveryError: apierrors.NewServiceUnavailable("unavailable"), wantError: true},
		{name: "resource removed during discovery", resources: []string{"virtualmachineinstances"}, discoveryError: apierrors.NewNotFound(schema.GroupResource{Group: "kubevirt.io"}, "v1"), wantError: true},
		{name: "list forbidden", resources: []string{"virtualmachineinstances"}, listError: apierrors.NewForbidden(worker.VMIResource.GroupResource(), "", errors.New("denied")), wantError: true, wantList: true},
		{name: "list namespace absent", resources: []string{"virtualmachineinstances"}, listError: apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, "control"), wantError: true, wantList: true},
		{name: "list timeout", resources: []string{"virtualmachineinstances"}, listError: apierrors.NewTimeoutError("timeout", 0), wantError: true, wantList: true},
		{name: "only unsupported version served", resources: []string{"virtualmachineinstances"}, version: "v1alpha3", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, params, _, _ := applianceFixture(t)
			_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			client := fake.NewClientset()
			discovery := client.Discovery().(*discoveryfake.FakeDiscovery)
			version := tc.version
			if version == "" {
				version = "v1"
			}
			if tc.resources != nil {
				list := &metav1.APIResourceList{GroupVersion: "kubevirt.io/" + version}
				for _, name := range tc.resources {
					list.APIResources = append(list.APIResources, metav1.APIResource{Name: name, Namespaced: true})
				}
				discovery.Resources = []*metav1.APIResourceList{list}
			}
			for resource, e := range map[string]error{"group": tc.groupError, "resource": tc.discoveryError} {
				if e != nil {
					client.PrependReactor("get", resource, func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, e })
				}
			}
			dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{worker.VMIResource: "VirtualMachineInstanceList"})
			if tc.listError != nil {
				dyn.PrependReactor("list", "virtualmachineinstances", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, tc.listError })
			}
			if tc.competing == "pod" {
				_, err = client.CoreV1().Pods(r.Prime.Namespace).Create(context.Background(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "other"}, Spec: corev1.PodSpec{Volumes: []corev1.Volume{{Name: "output", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: r.Prime.Name}}}}}}, metav1.CreateOptions{})
				if err != nil {
					t.Fatal(err)
				}
			} else if tc.competing != "" {
				claim := r.Prime.Name
				if tc.competing == "scratch" {
					claim = r.Attempt.Scratch.Name
				}
				phase := "Running"
				if tc.terminal {
					phase = "Succeeded"
				}
				vmi := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance", "metadata": map[string]any{"name": "other"}, "status": map[string]any{"phase": phase}, "spec": map[string]any{"volumes": []any{map[string]any{"name": "disk", "persistentVolumeClaim": map[string]any{"claimName": claim}}}}}}
				_, err = dyn.Resource(worker.VMIResource).Namespace(r.Prime.Namespace).Create(context.Background(), vmi, metav1.CreateOptions{})
				if err != nil {
					t.Fatal(err)
				}
			}
			p.Client = client
			p.VMClient = dyn
			err = p.applianceVolumesExclusive(context.Background(), r, false)
			if (err != nil) != tc.wantError {
				t.Fatalf("error=%v wantError=%v", err, tc.wantError)
			}
			listed := false
			for _, a := range dyn.Actions() {
				if a.GetVerb() == "list" {
					listed = true
				}
			}
			if listed != tc.wantList {
				t.Fatalf("VMI list=%v want=%v", listed, tc.wantList)
			}
		})
	}
}

func TestApplianceDetectsKubeVirtInstalledAfterAbsentCheck(t *testing.T) {
	p, params, _, _ := applianceFixture(t)
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	client := fake.NewClientset()
	p.Client = client
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{worker.VMIResource: "VirtualMachineInstanceList"})
	p.VMClient = dyn
	if err = p.applianceVolumesExclusive(context.Background(), r, false); err != nil {
		t.Fatal(err)
	}
	client.Discovery().(*discoveryfake.FakeDiscovery).Resources = []*metav1.APIResourceList{{GroupVersion: "kubevirt.io/v1", APIResources: []metav1.APIResource{{Name: "virtualmachineinstances", Namespaced: true}}}}
	dyn.PrependReactor("list", "virtualmachineinstances", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, state.ErrRecovery })
	if err = p.applianceVolumesExclusive(context.Background(), r, false); err == nil {
		t.Fatal("cached absence bypassed newly installed VMI API")
	}
}
