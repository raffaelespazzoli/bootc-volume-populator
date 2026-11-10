package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"regexp"
)

// VMResultOffset locates the result outside scratch GPT metadata and filesystem.
const VMResultOffset = 65536

// VMResultSlotBytes is the fixed scratch result reservation.
const VMResultSlotBytes = 4096

var vmMagic = []byte("BOOTCRESULTV2\x00\x00\x00")
var sha256Pattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var invocationPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var sourceDigestPattern = regexp.MustCompile(`^[^\s@]+/[^\s@]+@sha256:[a-f0-9]{64}$`)

// VMResult is the guest supervisor's v2 outcome, independently verified before use.
// It contains no arbitrary diagnostic fields or credential values.
type VMResult struct {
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
		return r, ErrInvalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return r, ErrInvalid
	}
	required := []string{"schemaVersion", "invocationId", "requestUid", "attemptSequence", "sourceDigest", "payloadSHA256", "converterExitCode", "outcome", "stage", "category", "bytes", "sha256"}
	// Check the exact closed key set before decoding a Go struct: encoding/json
	// otherwise accepts case aliases that could override a contradictory field.
	if len(fields) != len(required) {
		return r, ErrInvalid
	}
	for _, key := range required {
		raw, ok := fields[key]
		if !ok || bytes.Equal(raw, []byte("null")) {
			return r, ErrInvalid
		}
	}
	if json.Unmarshal(data, &r) != nil || r.SchemaVersion != 2 || !invocationPattern.MatchString(r.InvocationID) || r.RequestUID == "" || r.AttemptSequence < 1 || !sourceDigestPattern.MatchString(r.SourceDigest) || !sha256Pattern.MatchString(r.PayloadSHA256) || r.ConverterExitCode < 0 || r.ConverterExitCode > 255 {
		return VMResult{}, ErrInvalid
	}
	// Reuse the closed outcome vocabulary without reinterpreting v1 wire messages.
	outcome, _ := json.Marshal(Outcome{SchemaVersion: 1, Outcome: r.Outcome, Stage: r.Stage, Category: r.Category})
	if _, err := Decode(outcome); err != nil {
		return VMResult{}, ErrInvalid
	}
	if r.Bytes < 0 || r.Bytes > 20*1024*1024*1024 || r.Bytes%512 != 0 || r.SHA256 != "" && !sha256Pattern.MatchString(r.SHA256) {
		return VMResult{}, ErrInvalid
	}
	if r.Outcome == "succeeded" && (r.ConverterExitCode != 0 || r.Bytes < 1024*1024 || !sha256Pattern.MatchString(r.SHA256)) {
		return VMResult{}, ErrInvalid
	}
	return r, nil
}

// Matches binds a decoded result to the frozen current invocation.
func (r VMResult) Matches(e VMExpectation) bool {
	return r.InvocationID == e.InvocationID && r.RequestUID == e.RequestUID && r.AttemptSequence == e.AttemptSequence && r.SourceDigest == e.SourceDigest && r.PayloadSHA256 == e.PayloadSHA256
}

// DecodeVMSlot rejects incomplete writes, unsupported versions and ambiguous padding.
func DecodeVMSlot(slot []byte) (VMResult, error) {
	if len(slot) != VMResultSlotBytes || !bytes.Equal(slot[:16], vmMagic) {
		return VMResult{}, ErrInvalid
	}
	length := int(binary.LittleEndian.Uint32(slot[16:20]))
	if length < 1 || length > MaxOutcomeBytes {
		return VMResult{}, ErrInvalid
	}
	for _, b := range slot[20+length:] {
		if b != 0 {
			return VMResult{}, ErrInvalid
		}
	}
	return DecodeVMResult(slot[20 : 20+length])
}

// EncodeVMSlot produces one fixed-size, zero-padded supervisor write.
// Callers must fsync and shut down before an independent reader is launched.
func EncodeVMSlot(r VMResult) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return nil, ErrInvalid
	}
	if _, err = DecodeVMResult(data); err != nil {
		return nil, err
	}
	slot := make([]byte, VMResultSlotBytes)
	copy(slot, vmMagic)
	binary.LittleEndian.PutUint32(slot[16:20], uint32(len(data)))
	copy(slot[20:], data)
	return slot, nil
}
