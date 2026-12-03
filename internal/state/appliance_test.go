package state

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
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

func TestApplianceLogLevelRequired(t *testing.T) {
	record := func(level string) Record {
		r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "claim-uid"}, Identity{"controller", "prime", "prime-uid"})
		r.SchemaVersion = 3
		r.Phase = "in-progress"
		r.Cycle.AttemptsStarted = 1
		r.NextAttemptSequence = 2
		r.Attempt = &Attempt{Sequence: 1, Ordinal: 1, State: "reserved", StartedAt: "2026-12-03T00:00:00Z", Appliance: &ApplianceRuntime{InvocationID: "12345678-1234-1234-1234-123456789abc", Invocation: ApplianceInvocation{SecurityProfile: "restricted-kvm-v1", Resources: DefaultApplianceResources(), Image: storage.MeasuredAppliance, BuilderImage: storage.MeasuredBuilder, VerifierImage: storage.MeasuredAppliance, RuntimeSHA256: strings.Repeat("d", 64), ServiceAccount: "worker", DeadlineSeconds: 6600, LogLevel: level, Storage: &storage.Admission{Version: 2, Failure: &storage.Failure{Reason: "UnsupportedConfiguration"}}}}}
		return r
	}
	for _, level := range []string{"info", "debug"} {
		r := record(level)
		if err := r.Validate(); err != nil {
			t.Fatalf("%s rejected: %v", level, err)
		}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Decode(data); err != nil {
			t.Fatalf("decode %s: %v", level, err)
		}
	}
	for _, level := range []string{"", "trace"} {
		if err := record(level).Validate(); err != ErrRecovery {
			t.Fatalf("log level %q accepted: %v", level, err)
		}
	}
}
