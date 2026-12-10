//go:build e2e

package e2e

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

func TestBootcImageAPIValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spec  map[string]any
		valid bool
	}{
		{"image only", map[string]any{"image": "registry.example.test/fixture:v1"}, true},
		{"empty image", map[string]any{"image": ""}, false},
		{"missing image", map[string]any{}, false},
		{"non-string image", map[string]any{"image": 4}, false},
		{"tenant pull secret", map[string]any{"image": "registry.example.test/fixture:v1", "pullSecretRef": map[string]any{"name": "auth"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obj := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": v1alpha1.GroupVersion.String(),
				"kind":       "BootcImage",
				"metadata":   map[string]any{"name": "api-case", "namespace": framework.TenantNamespace},
				"spec":       tc.spec,
			}}
			err := env.Client.Create(t.Context(), obj, client.DryRunAll, client.FieldValidation("Strict"))
			if tc.valid && err != nil {
				t.Fatalf("valid source rejected: %v", err)
			}
			if !tc.valid && err == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
}
