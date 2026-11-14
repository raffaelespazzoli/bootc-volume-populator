package state

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func TestApplianceResourceEnvelope(t *testing.T) {
	if !ValidApplianceResources(DefaultApplianceResources()) {
		t.Fatal("measured envelope rejected")
	}
	for _, name := range []string{"guest-memory", "extra-device", "kvm", "missing-limit", "request-above-limit"} {
		t.Run(name, func(t *testing.T) {
			r := DefaultApplianceResources()
			switch name {
			case "guest-memory":
				r.Limits[corev1.ResourceMemory] = resource.MustParse("8Gi")
			case "extra-device":
				r.Limits["devices.example/node-disk"] = resource.MustParse("1")
			case "kvm":
				r.Requests["devices.kubevirt.io/kvm"] = resource.MustParse("2")
				r.Limits["devices.kubevirt.io/kvm"] = resource.MustParse("2")
			case "missing-limit":
				delete(r.Limits, corev1.ResourceCPU)
			case "request-above-limit":
				r.Requests[corev1.ResourceMemory] = resource.MustParse("16Gi")
			}
			if ValidApplianceResources(r) {
				t.Fatal("unsafe or unmeasured resource envelope")
			}
		})
	}
	r := DefaultApplianceResources()
	r.Limits[corev1.ResourceMemory] = resource.MustParse("16Gi")
	if !ValidApplianceResources(r) {
		t.Fatal("larger memory limit rejected")
	}
}
