package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"regexp"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
)

// VMResultOffset locates the result outside scratch GPT metadata and filesystem.
const VMResultOffset = 65536

// VMResultSlotBytes is the fixed scratch result reservation.
const VMResultSlotBytes = 4096

var vmMagic = []byte("BOOTCRESULTV2\x00\x00\x00")
var sha256Pattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var invocationPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var sourceDigestPattern = regexp.MustCompile(`^[^\s@]+/[^\s@]+@sha256:[a-f0-9]{64}$`)

func invalidVMResult(detail string) (VMResult, error) {
	diag.Note("VM result rejected", "detail", detail)
	return VMResult{}, ErrInvalid
}

// VMResult is the guest supervisor's v2 outcome, independently verified before use.
// It contains no arbitrary diagnostic fields or credential values.
type VMResult struct {
	PlannedBytes      int64  `json:"plannedBytes,omitempty"`
	OutputBytes       int64  `json:"outputBytes,omitempty"`
	SchemaVersion     int    `json:"schemaVersion"`
	InvocationID      string `json:"invocationId"`
	RequestUID        string `json:"requestUid"`
	AttemptSequence   int    `json:"attemptSequence"`
	SourceDigest      string `json:"sourceDigest"`
	PayloadSHA256     string `json:"payloadSHA256"`
	ConverterExitCode int    `json:"converterExitCode"`
	Outcome           string `json:"outcome"`
	Stage             string `json:"stage"`
	Category          string `json:"category"`
	Bytes             int64  `json:"bytes"`
	SHA256            string `json:"sha256"`
}

// VMExpectation is supplied by trusted invocation state, never from the result slot.
type VMExpectation struct {
	StorageVersion  int   `json:",omitempty"`
	RequestedBytes  int64 `json:",omitempty"`
	InvocationID    string
	RequestUID      string
	AttemptSequence int
	SourceDigest    string
	PayloadSHA256   string
	ArtifactBytes   int64
}

// DecodeVMResult validates the complete bounded v2 result, including required zero fields.
func DecodeVMResult(data []byte) (VMResult, error) {
	var r VMResult
	if ValidateJSON(data, MaxOutcomeBytes) != nil {
		return invalidVMResult("decode")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return invalidVMResult("decode")
	}
	required := []string{"schemaVersion", "invocationId", "requestUid", "attemptSequence", "sourceDigest", "payloadSHA256", "converterExitCode", "outcome", "stage", "category", "bytes", "sha256"}
	var version int
	if json.Unmarshal(fields["schemaVersion"], &version) != nil {
		return invalidVMResult("decode")
	}
	if version == 3 {
		required = append(required, "plannedBytes", "outputBytes")
	}
	// Check the exact closed key set before decoding a Go struct: encoding/json
	// otherwise accepts case aliases that could override a contradictory field.
	if len(fields) != len(required) {
		return invalidVMResult("decode")
	}
	for _, key := range required {
		raw, ok := fields[key]
		if !ok || bytes.Equal(raw, []byte("null")) {
			return invalidVMResult("decode")
		}
	}
	if json.Unmarshal(data, &r) != nil || (r.SchemaVersion != 2 && r.SchemaVersion != 3) || !invocationPattern.MatchString(r.InvocationID) || r.RequestUID == "" || r.AttemptSequence < 1 || !sourceDigestPattern.MatchString(r.SourceDigest) || !sha256Pattern.MatchString(r.PayloadSHA256) || r.ConverterExitCode < 0 || r.ConverterExitCode > 255 {
		return invalidVMResult("shape")
	}
	// Reuse the closed outcome vocabulary without reinterpreting v1 wire messages.
	outcome, _ := json.Marshal(Outcome{SchemaVersion: 1, Outcome: r.Outcome, Stage: r.Stage, Category: r.Category})
	if _, err := Decode(outcome); err != nil {
		return invalidVMResult("shape")
	}
	if r.Bytes < 0 || r.SchemaVersion == 2 && r.Bytes > 20*1024*1024*1024 || r.Bytes%512 != 0 || r.SHA256 != "" && !sha256Pattern.MatchString(r.SHA256) {
		return invalidVMResult("shape")
	}
	if r.Outcome == "succeeded" && (r.ConverterExitCode != 0 || r.Bytes < 1024*1024 || !sha256Pattern.MatchString(r.SHA256)) {
		return invalidVMResult("shape")
	}
	if r.SchemaVersion == 3 && (r.PlannedBytes < 0 || r.PlannedBytes%512 != 0 || r.OutputBytes < 0 || r.OutputBytes%512 != 0 || r.Outcome == "succeeded" && (r.PlannedBytes < 1048576 || r.Bytes != r.PlannedBytes || r.Bytes > r.OutputBytes)) {
		return invalidVMResult("shape")
	}
	return r, nil
}

// Matches binds a decoded result to the frozen current invocation.
func (r VMResult) Matches(e VMExpectation) bool {
	return (e.StorageVersion == 2 && r.SchemaVersion == 3 || e.StorageVersion != 2 && r.SchemaVersion == 2) && r.InvocationID == e.InvocationID && r.RequestUID == e.RequestUID && r.AttemptSequence == e.AttemptSequence && r.SourceDigest == e.SourceDigest && r.PayloadSHA256 == e.PayloadSHA256
}

// DecodeVMSlot rejects incomplete writes, unsupported versions and ambiguous padding.
func DecodeVMSlot(slot []byte) (VMResult, error) {
	if len(slot) != VMResultSlotBytes || !bytes.Equal(slot[:16], vmMagic) {
		return invalidVMResult("shape")
	}
	length := int(binary.LittleEndian.Uint32(slot[16:20]))
	if length < 1 || length > MaxOutcomeBytes {
		return invalidVMResult("shape")
	}
	for _, b := range slot[20+length:] {
		if b != 0 {
			return invalidVMResult("shape")
		}
	}
	return DecodeVMResult(slot[20 : 20+length])
}

// EncodeVMSlot produces one fixed-size, zero-padded supervisor write.
// Callers must fsync and shut down before an independent reader is launched.
func EncodeVMSlot(r VMResult) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil {
		_ = diag.Error(err, "VM result marshal failed")
		return nil, ErrInvalid
	}
	if _, err = DecodeVMResult(data); err != nil {
		return nil, diag.Error(err, "VM result self-validation failed")
	}
	slot := make([]byte, VMResultSlotBytes)
	copy(slot, vmMagic)
	binary.LittleEndian.PutUint32(slot[16:20], uint32(len(data)))
	copy(slot[20:], data)
	return slot, nil
}

// SizeMatches validates the planned artifact against the frozen request, never zero unknown size.
func (r VMResult) SizeMatches(e VMExpectation) bool {
	if e.StorageVersion == 2 {
		return r.SchemaVersion == 3 && r.PlannedBytes >= 1048576 && r.Bytes == r.PlannedBytes && r.Bytes <= e.RequestedBytes && r.Bytes <= r.OutputBytes
	}
	return r.SchemaVersion == 2 && r.Bytes == e.ArtifactBytes
}

func (r VMResult) MarshalJSON() ([]byte, error) {
	type plain VMResult
	if r.SchemaVersion != 3 {
		return json.Marshal(plain(r))
	}
	return json.Marshal(struct {
		plain
		Planned int64 `json:"plannedBytes"`
		Output  int64 `json:"outputBytes"`
	}{plain(r), r.PlannedBytes, r.OutputBytes})
}
