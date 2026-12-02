package state

import (
	"encoding/json"
	"regexp"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
)

// VMInvocation freezes the appliance/payload pair and measured target profile.
type VMInvocation struct {
	Storage         *storage.Admission `json:"storage,omitempty"`
	ApplianceImage  string             `json:"applianceImage"`
	BuilderImage    string             `json:"builderImage"`
	VerifierImage   string             `json:"verifierImage"`
	PayloadSHA256   string             `json:"payloadSHA256"`
	ServiceAccount  string             `json:"serviceAccount"`
	StorageClass    string             `json:"storageClass"`
	ScratchBytes    int64              `json:"scratchBytes"`
	OutputBytes     int64              `json:"outputBytes"`
	ArtifactBytes   int64              `json:"artifactBytes"`
	DeadlineSeconds int                `json:"deadlineSeconds"`
}

// VMRuntime binds API identities and positive cessation evidence for one invocation.
type VMRuntime struct {
	CapacityResult    *protocol.VMResult `json:"capacityResult,omitempty"`
	CreateRequestedAt string             `json:"createRequestedAt,omitempty"`
	StopRequestedAt   string             `json:"stopRequestedAt,omitempty"`
	InvocationID      string             `json:"invocationId"`
	Invocation        VMInvocation       `json:"invocation"`
	PayloadSecret     *Identity          `json:"payloadSecret,omitempty"`
	VMI               *Identity          `json:"vmi,omitempty"`
	Launchers         []Identity         `json:"launchers,omitempty"`
	Verifier          *Identity          `json:"verifier,omitempty"`
	// WritersStoppedAt is set only after exact VMI and all launchers are observed terminal.
	// Absence alone cannot establish this evidence.
	WritersStoppedAt string `json:"writersStoppedAt,omitempty"`
}

// VMVerification retains the independent verifier and writer chain through handoff.
type VMVerification struct {
	PlannedBytes      int64      `json:"plannedBytes,omitempty"`
	OutputBytes       int64      `json:"outputBytes,omitempty"`
	InvocationID      string     `json:"invocationId"`
	PayloadSHA256     string     `json:"payloadSHA256"`
	VMI               Identity   `json:"vmi"`
	Launchers         []Identity `json:"launchers"`
	Verifier          Identity   `json:"verifier"`
	ScratchUID        string     `json:"scratchUid"`
	ConverterExitCode int        `json:"converterExitCode"`
	VerifierExitCode  int        `json:"verifierExitCode"`
	Bytes             int64      `json:"bytes"`
	SHA256            string     `json:"sha256"`
	WritersStoppedAt  string     `json:"writersStoppedAt"`
}

// VMExpectation returns only the already-accepted identities passed to the verifier.
func (r Record) VMExpectation() protocol.VMExpectation {
	if r.Attempt == nil || r.Attempt.VM == nil || r.Input == nil {
		return protocol.VMExpectation{}
	}
	v := r.Attempt.VM
	e := protocol.VMExpectation{InvocationID: v.InvocationID, RequestUID: r.Request.UID, AttemptSequence: r.Attempt.Sequence, SourceDigest: r.Input.ResolvedDigest, PayloadSHA256: v.Invocation.PayloadSHA256, ArtifactBytes: v.Invocation.ArtifactBytes}
	if v.Invocation.Storage != nil && v.Invocation.Storage.Version == 2 {
		e.StorageVersion = 2
		e.RequestedBytes = v.Invocation.OutputBytes
	}
	return e
}

func (r Record) validateVM() error {
	if r.SchemaVersion == 3 {
		return nil
	}
	if r.SchemaVersion == 1 {
		if r.Attempt != nil && r.Attempt.VM != nil || r.Result != nil && r.Result.VM != nil {
			return ErrRecovery
		}
		return nil
	}
	if r.Attempt == nil {
		return nil
	}
	v := r.Attempt.VM
	if v == nil || r.Attempt.Invocation != nil || !regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`).MatchString(v.InvocationID) {
		return ErrRecovery
	}
	i := v.Invocation
	imagePattern := regexp.MustCompile(`^quay\.io/[^\s@]+@sha256:[a-f0-9]{64}$`)
	if !imagePattern.MatchString(i.ApplianceImage) || !imagePattern.MatchString(i.BuilderImage) || !imagePattern.MatchString(i.VerifierImage) || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(i.PayloadSHA256) || i.ServiceAccount == "" || i.DeadlineSeconds < 300 || i.DeadlineSeconds > 7200 {
		return ErrRecovery
	}
	if i.Storage == nil {
		className := regexp.MustCompile(`^[a-z0-9](?:[-a-z0-9.]*[a-z0-9])?$`)
		if i.StorageClass == "" || len(i.StorageClass) > 253 || !className.MatchString(i.StorageClass) || i.ScratchBytes != storage.ScratchBytes || i.OutputBytes != storage.OutputBytes || i.ArtifactBytes != storage.RawBytes {
			return ErrRecovery
		}
	} else {
		if !i.Storage.Valid() {
			return ErrRecovery
		}
		if i.Storage.Failure != nil {
			if r.Input != nil || r.Attempt.Worker != nil || r.Attempt.Scratch != nil || r.Attempt.CredentialCopy != nil || v.PayloadSecret != nil || v.CreateRequestedAt != "" {
				return ErrRecovery
			}
		} else {
			p := i.Storage.Profile
			if i.ApplianceImage != storage.MeasuredAppliance || i.BuilderImage != p.BuilderImage || i.StorageClass != p.OutputClass || i.ScratchBytes != p.ScratchBytes || i.OutputBytes != p.OutputBytes || i.ArtifactBytes != p.RawBytes || p.SizingVersion != 2 && r.Input != nil && r.Input.ResolvedDigest != p.SourceDigest {
				return ErrRecovery
			}
		}
	}
	for _, id := range []*Identity{v.PayloadSecret, v.VMI, v.Verifier, r.Attempt.Worker, r.Attempt.Scratch} {
		if id != nil && (!validID(*id) || id.Namespace != r.Prime.Namespace) {
			return ErrRecovery
		}
	}
	seen := map[string]bool{}
	for _, id := range v.Launchers {
		if !validID(id) || id.Namespace != r.Prime.Namespace || seen[id.UID] {
			return ErrRecovery
		}
		seen[id.UID] = true
	}
	if (r.Attempt.Worker != nil || v.VMI != nil || len(v.Launchers) > 0 || v.Verifier != nil || v.WritersStoppedAt != "") && v.CreateRequestedAt == "" {
		return ErrRecovery
	}
	if v.CreateRequestedAt != "" && !validTime(v.CreateRequestedAt) || v.StopRequestedAt != "" && (!validTime(v.StopRequestedAt) || r.Attempt.Worker == nil) {
		return ErrRecovery
	}
	if v.VMI != nil && r.Attempt.Worker == nil || len(v.Launchers) > 0 && v.VMI == nil || r.Attempt.Worker != nil && v.PayloadSecret == nil {
		return ErrRecovery
	}
	if v.WritersStoppedAt != "" && (!validTime(v.WritersStoppedAt) || v.VMI == nil || len(v.Launchers) == 0) {
		return ErrRecovery
	}
	if v.Verifier != nil && v.WritersStoppedAt == "" {
		return ErrRecovery
	}
	if v.CapacityResult != nil {
		data, _ := json.Marshal(v.CapacityResult)
		x, err := protocol.DecodeVMResult(data)
		if err != nil || i.Storage == nil || i.Storage.Version != 2 || !x.Matches(r.VMExpectation()) || x.Outcome != "failed" || x.Category != "InsufficientCapacity" || x.ConverterExitCode == 0 || x.Bytes != 0 || x.PlannedBytes < 1048576 || x.PlannedBytes <= min(i.OutputBytes, x.OutputBytes) || x.OutputBytes <= 0 || r.Phase != "failed" || r.Result != nil || v.Verifier == nil || v.WritersStoppedAt == "" {
			return ErrRecovery
		}
	}
	if r.Result == nil {
		return nil
	}
	x := r.Result.VM
	if x == nil || v.Verifier == nil || v.VMI == nil || r.Attempt.Scratch == nil || x.InvocationID != v.InvocationID || x.PayloadSHA256 != i.PayloadSHA256 || x.VMI != *v.VMI || x.Verifier != *v.Verifier || x.ScratchUID != r.Attempt.Scratch.UID || x.ConverterExitCode != 0 || x.VerifierExitCode != 0 || !((i.Storage == nil || i.Storage.Version == 1) && x.Bytes == i.ArtifactBytes && x.PlannedBytes == 0 && x.OutputBytes == 0 || i.Storage != nil && i.Storage.Version == 2 && x.Bytes >= 1048576 && x.Bytes%512 == 0 && x.Bytes == x.PlannedBytes && x.Bytes <= i.OutputBytes && x.Bytes <= x.OutputBytes && x.OutputBytes%512 == 0) || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(x.SHA256) || x.WritersStoppedAt != v.WritersStoppedAt || len(x.Launchers) != len(v.Launchers) {
		return ErrRecovery
	}
	for j, id := range x.Launchers {
		if id != v.Launchers[j] {
			return ErrRecovery
		}
	}
	return nil
}

func requiredVMFields(fields map[string]json.RawMessage) bool {
	raw, ok := fields["attempt"]
	if !ok {
		return true
	}
	var attempt, vm, invocation map[string]json.RawMessage
	if json.Unmarshal(raw, &attempt) != nil || !requiredFields(attempt, "vm") || json.Unmarshal(attempt["vm"], &vm) != nil || !requiredFields(vm, "invocationId", "invocation") || json.Unmarshal(vm["invocation"], &invocation) != nil || !requiredFields(invocation, "applianceImage", "builderImage", "verifierImage", "payloadSHA256", "serviceAccount", "storageClass", "scratchBytes", "outputBytes", "artifactBytes", "deadlineSeconds") {
		return false
	}
	if raw, ok = fields["result"]; ok {
		var result, evidence map[string]json.RawMessage
		if json.Unmarshal(raw, &result) != nil || !requiredFields(result, "vm") || json.Unmarshal(result["vm"], &evidence) != nil || !requiredFields(evidence, "invocationId", "payloadSHA256", "vmi", "launchers", "verifier", "scratchUid", "converterExitCode", "verifierExitCode", "bytes", "sha256", "writersStoppedAt") {
			return false
		}
	}
	return true
}

// CapacityFailure returns trusted bounded capacity diagnostics, never completion authority.
func (r Record) CapacityFailure() *storage.Failure {
	if r.Attempt != nil && r.Attempt.Appliance != nil {
		a := r.Attempt.Appliance
		if x := a.CapacityResult; x != nil {
			return &storage.Failure{Reason: "InsufficientCapacity", Volume: "output", RequiredBytes: x.PlannedBytes, AvailableBytes: min(r.ApplianceExpectation().RequestedBytes, x.OutputBytes)}
		}
		if a.Invocation.Storage != nil {
			return a.Invocation.Storage.Failure
		}
		return nil
	}

	if r.Attempt == nil || r.Attempt.VM == nil {
		return nil
	}
	v := r.Attempt.VM
	if x := v.CapacityResult; x != nil {
		return &storage.Failure{Reason: "InsufficientCapacity", Volume: "output", RequiredBytes: x.PlannedBytes, AvailableBytes: min(v.Invocation.OutputBytes, x.OutputBytes)}
	}
	if v.Invocation.Storage != nil {
		return v.Invocation.Storage.Failure
	}
	return nil
}
