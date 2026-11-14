package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
)

var applianceMagic = []byte("BOOTCAPPLIANCEV1")

// ApplianceResult is the closed schema-4 result for the packaged Pod appliance.
// Schema 3 is already owned by the retained VM runtime and is never reinterpreted.
type ApplianceResult struct {
	SchemaVersion     int    `json:"schemaVersion"`
	InvocationID      string `json:"invocationId"`
	RequestUID        string `json:"requestUid"`
	WorkerUID         string `json:"workerUid"`
	AttemptSequence   int    `json:"attemptSequence"`
	SourceDigest      string `json:"sourceDigest"`
	RuntimeSHA256     string `json:"runtimeSHA256"`
	ConverterExitCode int    `json:"converterExitCode"`
	Outcome           string `json:"outcome"`
	Stage             string `json:"stage"`
	Category          string `json:"category"`
	Bytes             int64  `json:"bytes"`
	SHA256            string `json:"sha256"`
	PlannedBytes      int64  `json:"plannedBytes"`
	OutputBytes       int64  `json:"outputBytes"`
}

// ApplianceExpectation comes only from the controller's immutable attempt state.
type ApplianceExpectation struct {
	InvocationID    string
	RequestUID      string
	WorkerUID       string
	AttemptSequence int
	SourceDigest    string
	RuntimeSHA256   string
	RequestedBytes  int64
}

// DecodeApplianceResult rejects every old runtime, alias, unknown or missing key.
func DecodeApplianceResult(data []byte) (ApplianceResult, error) {
	var result ApplianceResult
	if ValidateJSON(data, MaxOutcomeBytes) != nil {
		return result, ErrInvalid
	}
	var fields map[string]json.RawMessage
	required := []string{"schemaVersion", "invocationId", "requestUid", "workerUid", "attemptSequence", "sourceDigest", "runtimeSHA256", "converterExitCode", "outcome", "stage", "category", "bytes", "sha256", "plannedBytes", "outputBytes"}
	if json.Unmarshal(data, &fields) != nil || len(fields) != len(required) {
		return result, ErrInvalid
	}
	for _, key := range required {
		if raw, ok := fields[key]; !ok || bytes.Equal(raw, []byte("null")) {
			return result, ErrInvalid
		}
	}
	if json.Unmarshal(data, &result) != nil || result.SchemaVersion != 4 || !invocationPattern.MatchString(result.WorkerUID) {
		return ApplianceResult{}, ErrInvalid
	}
	// Share numerical/outcome validation without admitting appliance wire data to
	// any VM decoder or recovery path.
	common := VMResult{SchemaVersion: 3, InvocationID: result.InvocationID, RequestUID: result.RequestUID, AttemptSequence: result.AttemptSequence, SourceDigest: result.SourceDigest, PayloadSHA256: result.RuntimeSHA256, ConverterExitCode: result.ConverterExitCode, Outcome: result.Outcome, Stage: result.Stage, Category: result.Category, Bytes: result.Bytes, SHA256: result.SHA256, PlannedBytes: result.PlannedBytes, OutputBytes: result.OutputBytes}
	raw, _ := json.Marshal(common)
	if _, e := DecodeVMResult(raw); e != nil {
		return ApplianceResult{}, ErrInvalid
	}
	return result, nil
}

// Matches verifies the exact Pod/request/tooling identity and successful bounds.
func (r ApplianceResult) Matches(e ApplianceExpectation) bool {
	return r.SchemaVersion == 4 && r.InvocationID == e.InvocationID && r.RequestUID == e.RequestUID && r.WorkerUID == e.WorkerUID && r.AttemptSequence == e.AttemptSequence && r.SourceDigest == e.SourceDigest && r.RuntimeSHA256 == e.RuntimeSHA256
}

// SizeMatches enforces both the PVC request and independently measured backing capacity.
func (r ApplianceResult) SizeMatches(e ApplianceExpectation) bool {
	return r.PlannedBytes >= 1048576 && r.PlannedBytes%512 == 0 && r.Bytes == r.PlannedBytes && r.Bytes <= e.RequestedBytes && r.Bytes <= r.OutputBytes
}

// EncodeApplianceSlot frames a bounded result separately from all VM slots.
func EncodeApplianceSlot(r ApplianceResult) ([]byte, error) {
	data, e := json.Marshal(r)
	if e != nil {
		return nil, ErrInvalid
	}
	if _, e = DecodeApplianceResult(data); e != nil {
		return nil, e
	}
	slot := make([]byte, VMResultSlotBytes)
	copy(slot, applianceMagic)
	binary.LittleEndian.PutUint32(slot[16:20], uint32(len(data)))
	copy(slot[20:], data)
	return slot, nil
}

// DecodeApplianceSlot rejects partial writes, nonzero padding and legacy magic.
func DecodeApplianceSlot(slot []byte) (ApplianceResult, error) {
	if len(slot) != VMResultSlotBytes || !bytes.Equal(slot[:16], applianceMagic) {
		return ApplianceResult{}, ErrInvalid
	}
	n := int(binary.LittleEndian.Uint32(slot[16:20]))
	if n < 1 || n > MaxOutcomeBytes {
		return ApplianceResult{}, ErrInvalid
	}
	for _, b := range slot[20+n:] {
		if b != 0 {
			return ApplianceResult{}, ErrInvalid
		}
	}
	return DecodeApplianceResult(slot[20 : 20+n])
}
