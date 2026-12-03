package state

import (
	"encoding/json"
	"regexp"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
)

// ApplianceInvocation freezes the packaged runtime and storage selection.
type ApplianceInvocation struct {
	SecurityProfile      string                      `json:"securityProfile"`
	Resources            corev1.ResourceRequirements `json:"resources"`
	Image                string                      `json:"image"`
	BuilderImage         string                      `json:"builderImage,omitempty"`
	BuilderArchiveSHA256 string                      `json:"builderArchiveSHA256,omitempty"`
	TrustSHA256          string                      `json:"trustSHA256,omitempty"`
	VerifierImage        string                      `json:"verifierImage"`
	RuntimeSHA256        string                      `json:"runtimeSHA256"`
	ServiceAccount       string                      `json:"serviceAccount"`
	DeadlineSeconds      int                         `json:"deadlineSeconds"`
	LogLevel             string                      `json:"logLevel,omitempty"`
	Storage              *storage.Admission          `json:"storage"`
}

// ApplianceRuntime retains Pod-specific creation, cessation and verification.
type ApplianceRuntime struct {
	InvocationID      string                    `json:"invocationId"`
	Invocation        ApplianceInvocation       `json:"invocation"`
	ConfigMap         *Identity                 `json:"configMap,omitempty"`
	CreateRequestedAt string                    `json:"createRequestedAt,omitempty"`
	StopRequestedAt   string                    `json:"stopRequestedAt,omitempty"`
	WritersStoppedAt  string                    `json:"writersStoppedAt,omitempty"`
	Verifier          *Identity                 `json:"verifier,omitempty"`
	CapacityResult    *protocol.ApplianceResult `json:"capacityResult,omitempty"`
}

// ApplianceVerification is durable proof retained across library handoff.
type ApplianceVerification struct {
	InvocationID      string   `json:"invocationId"`
	RuntimeSHA256     string   `json:"runtimeSHA256"`
	Verifier          Identity `json:"verifier"`
	ScratchUID        string   `json:"scratchUid"`
	ConverterExitCode int      `json:"converterExitCode"`
	VerifierExitCode  int      `json:"verifierExitCode"`
	Bytes             int64    `json:"bytes"`
	SHA256            string   `json:"sha256"`
	PlannedBytes      int64    `json:"plannedBytes"`
	OutputBytes       int64    `json:"outputBytes"`
	WritersStoppedAt  string   `json:"writersStoppedAt"`
}

// StorageAdmission returns the frozen storage policy without changing runtime identity.
func (r Record) StorageAdmission() *storage.Admission {
	if r.Attempt == nil {
		return nil
	}
	if r.Attempt.Appliance != nil {
		return r.Attempt.Appliance.Invocation.Storage
	}
	if r.Attempt.VM != nil {
		return r.Attempt.VM.Invocation.Storage
	}
	return nil
}

// ApplianceExpectation binds a verifier to the already-persisted exact Pod UID.
func (r Record) ApplianceExpectation() protocol.ApplianceExpectation {
	if r.Attempt == nil || r.Attempt.Appliance == nil || r.Attempt.Worker == nil || r.Input == nil {
		return protocol.ApplianceExpectation{}
	}
	a := r.Attempt.Appliance
	e := protocol.ApplianceExpectation{InvocationID: a.InvocationID, RequestUID: r.Request.UID, WorkerUID: r.Attempt.Worker.UID, AttemptSequence: r.Attempt.Sequence, SourceDigest: r.Input.ResolvedDigest, RuntimeSHA256: a.Invocation.RuntimeSHA256}
	if policy := a.Invocation.Storage; policy != nil && policy.Profile != nil {
		e.RequestedBytes = policy.Profile.OutputBytes
	}
	return e
}

func (r Record) validateAppliance() error {
	if r.SchemaVersion != 3 {
		if r.Attempt != nil && r.Attempt.Appliance != nil || r.Result != nil && r.Result.Appliance != nil {
			return ErrRecovery
		}
		return nil
	}
	if r.Attempt == nil {
		return ErrRecovery
	}
	a := r.Attempt.Appliance
	if a == nil || r.Attempt.VM != nil || r.Attempt.Invocation != nil || r.Result != nil && r.Result.VM != nil || !regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`).MatchString(a.InvocationID) {
		return ErrRecovery
	}
	i := a.Invocation
	pinned := regexp.MustCompile(`^quay\.io/[^\s@]+@sha256:[a-f0-9]{64}$`)
	hash := regexp.MustCompile(`^[a-f0-9]{64}$`)
	if i.SecurityProfile != "restricted-kvm-v1" || !ValidApplianceResources(i.Resources) || !pinned.MatchString(i.Image) || !pinned.MatchString(i.VerifierImage) || !hash.MatchString(i.RuntimeSHA256) || i.TrustSHA256 != "" && !hash.MatchString(i.TrustSHA256) || i.ServiceAccount == "" || i.DeadlineSeconds < 300 || i.DeadlineSeconds > 7200 || i.LogLevel != "info" && i.LogLevel != "debug" || i.Storage == nil || !i.Storage.Valid() {
		return ErrRecovery
	}
	if i.BuilderArchiveSHA256 != "" {
		if i.BuilderImage != "" || !hash.MatchString(i.BuilderArchiveSHA256) || i.Storage.Profile != nil && i.BuilderArchiveSHA256 != i.Storage.Profile.BuilderArchiveSHA256 {
			return ErrRecovery
		}
	} else if !pinned.MatchString(i.BuilderImage) {
		return ErrRecovery
	}
	if i.Storage.Failure != nil {
		if r.Input != nil || r.Attempt.Worker != nil || r.Attempt.Scratch != nil || r.Attempt.CredentialCopy != nil || a.ConfigMap != nil || a.CreateRequestedAt != "" {
			return ErrRecovery
		}
	} else if i.Storage.Version != 2 || i.Storage.Profile.SizingVersion != 2 || i.BuilderArchiveSHA256 == "" && i.BuilderImage != i.Storage.Profile.BuilderImage {
		return ErrRecovery
	}
	for _, id := range []*Identity{a.ConfigMap, a.Verifier, r.Attempt.Worker, r.Attempt.Scratch} {
		if id != nil && (!validID(*id) || id.Namespace != r.Prime.Namespace) {
			return ErrRecovery
		}
	}
	if a.CreateRequestedAt != "" && !validTime(a.CreateRequestedAt) || a.StopRequestedAt != "" && (!validTime(a.StopRequestedAt) || r.Attempt.Worker == nil) {
		return ErrRecovery
	}
	if r.Attempt.Worker != nil && (a.ConfigMap == nil || a.CreateRequestedAt == "") || a.WritersStoppedAt != "" && (!validTime(a.WritersStoppedAt) || r.Attempt.Worker == nil) || a.Verifier != nil && a.WritersStoppedAt == "" {
		return ErrRecovery
	}
	if a.CapacityResult != nil {
		data, _ := json.Marshal(a.CapacityResult)
		x, e := protocol.DecodeApplianceResult(data)
		if e != nil || !x.Matches(r.ApplianceExpectation()) || x.Outcome != "failed" || x.Category != "InsufficientCapacity" || x.ConverterExitCode == 0 || x.Bytes != 0 || x.PlannedBytes < 1048576 || x.PlannedBytes <= min(r.ApplianceExpectation().RequestedBytes, x.OutputBytes) || x.OutputBytes <= 0 || r.Phase != "failed" || r.Result != nil || a.Verifier == nil || a.WritersStoppedAt == "" {
			return ErrRecovery
		}
	}
	if r.Result == nil {
		return nil
	}
	x := r.Result.Appliance
	if x == nil || a.Verifier == nil || r.Attempt.Scratch == nil || x.InvocationID != a.InvocationID || x.RuntimeSHA256 != i.RuntimeSHA256 || x.Verifier != *a.Verifier || x.ScratchUID != r.Attempt.Scratch.UID || x.ConverterExitCode != 0 || x.VerifierExitCode != 0 || x.Bytes < 1048576 || x.Bytes%512 != 0 || x.Bytes != x.PlannedBytes || x.Bytes > r.ApplianceExpectation().RequestedBytes || x.Bytes > x.OutputBytes || x.OutputBytes%512 != 0 || !hash.MatchString(x.SHA256) || x.WritersStoppedAt != a.WritersStoppedAt || a.WritersStoppedAt == "" {
		return ErrRecovery
	}
	return nil
}

// sameJSONShape enforces exact key casing/presence for new records, including
// required zero fields, without changing retained v1/v2 decoding semantics.
func sameJSONShape(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			other, ok := y[k]
			if !ok || !sameJSONShape(v, other) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i, v := range x {
			if !sameJSONShape(v, y[i]) {
				return false
			}
		}
		return true
	case string:
		_, ok := b.(string)
		return ok
	case float64:
		_, ok := b.(float64)
		return ok
	case bool:
		_, ok := b.(bool)
		return ok
	case nil:
		return b == nil
	default:
		return false
	}
}

// DefaultApplianceResources is the measured outer Pod envelope, independent of guest limits.
func DefaultApplianceResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("9Gi"), corev1.ResourceEphemeralStorage: resource.MustParse("16Gi"), "devices.kubevirt.io/kvm": resource.MustParse("1")}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2"), corev1.ResourceMemory: resource.MustParse("12Gi"), corev1.ResourceEphemeralStorage: resource.MustParse("24Gi"), "devices.kubevirt.io/kvm": resource.MustParse("1")}}
}

// ValidApplianceResources allows larger administrator envelopes, never less than
// the measured profile or additional device/resource claims.
func ValidApplianceResources(r corev1.ResourceRequirements) bool {
	d := DefaultApplianceResources()
	if len(r.Claims) != 0 || len(r.Requests) != len(d.Requests) || len(r.Limits) != len(d.Limits) {
		return false
	}
	for k, min := range d.Requests {
		v, ok := r.Requests[k]
		limit, has := r.Limits[k]
		if !ok || !has || v.Cmp(min) < 0 || limit.Cmp(v) < 0 {
			return false
		}
	}
	for k, min := range d.Limits {
		v, ok := r.Limits[k]
		if !ok || v.Cmp(min) < 0 {
			return false
		}
	}
	kvm := resource.MustParse("1")
	req := r.Requests["devices.kubevirt.io/kvm"]
	limit := r.Limits["devices.kubevirt.io/kvm"]
	return req.Cmp(kvm) == 0 && limit.Cmp(kvm) == 0
}
