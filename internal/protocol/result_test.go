package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
)

func validVMResult() VMResult {
	return VMResult{SchemaVersion: 2, InvocationID: "12345678-1234-1234-1234-123456789abc", RequestUID: "request-uid", AttemptSequence: 1, SourceDigest: "quay.io/example/source@sha256:" + strings.Repeat("a", 64), PayloadSHA256: strings.Repeat("b", 64), ConverterExitCode: 0, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: 10 * 1024 * 1024 * 1024, SHA256: strings.Repeat("c", 64)}
}

// encodeVMSlot is test-only fixture packing for DecodeVMSlot.
func encodeVMSlot(r VMResult) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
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

func TestVMSlotRejectsPartialCorruptAndInvalid(t *testing.T) {
	good, err := encodeVMSlot(validVMResult())
	if err != nil {
		t.Fatal(err)
	}
	if len(vmMagic) != 16 {
		t.Fatal("magic must be 16 bytes")
	}
	if got, err := DecodeVMSlot(good); err != nil || got != validVMResult() {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	for name, mutate := range map[string]func([]byte) []byte{
		"partial":        func(b []byte) []byte { return b[:2048] },
		"empty":          func(b []byte) []byte { return make([]byte, len(b)) },
		"magic":          func(b []byte) []byte { b[0] ^= 1; return b },
		"oversize":       func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:20], 2049); return b },
		"padding":        func(b []byte) []byte { b[len(b)-1] = 1; return b },
		"truncated-json": func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:20], 1); return b },
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeVMSlot(mutate(bytes.Clone(good))); err == nil {
				t.Fatal("accepted corrupt slot")
			}
		})
	}
}
func TestVMResultRequiresExitAndIdentity(t *testing.T) {
	data, _ := json.Marshal(validVMResult())
	for _, key := range []string{"converterExitCode", "requestUid", "attemptSequence", "sourceDigest", "payloadSHA256", "bytes", "sha256"} {
		t.Run(key, func(t *testing.T) {
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(data, &fields)
			delete(fields, key)
			bad, _ := json.Marshal(fields)
			if _, err := DecodeVMResult(bad); err == nil {
				t.Fatal("accepted missing required field")
			}
		})
	}
	for name, mutate := range map[string]func(*VMResult){
		"nonzero-exit":        func(r *VMResult) { r.ConverterExitCode = 1 },
		"unsupported-version": func(r *VMResult) { r.SchemaVersion = 1 },
		"unknown-category":    func(r *VMResult) { r.Category = "Other" },
		"negative-exit":       func(r *VMResult) { r.ConverterExitCode = -1 },
		"oversize-output":     func(r *VMResult) { r.Bytes = 21 * 1024 * 1024 * 1024 },
		"unaligned-output":    func(r *VMResult) { r.Bytes++ },
		"empty-hash":          func(r *VMResult) { r.SHA256 = "" },
	} {
		t.Run(name, func(t *testing.T) {
			r := validVMResult()
			mutate(&r)
			b, _ := json.Marshal(r)
			if _, err := DecodeVMResult(b); err == nil {
				t.Fatal("accepted invalid result")
			}
		})
	}
	duplicate := append([]byte(`{"converterExitCode":1,`), data[1:]...)
	if _, err := DecodeVMResult(duplicate); err == nil {
		t.Fatal("accepted duplicate exit")
	}
	r := validVMResult()
	expected := VMExpectation{InvocationID: r.InvocationID, RequestUID: r.RequestUID, AttemptSequence: r.AttemptSequence, SourceDigest: r.SourceDigest, PayloadSHA256: r.PayloadSHA256, ArtifactBytes: r.Bytes}
	if !r.Matches(expected) {
		t.Fatal("valid invocation mismatch")
	}
	expected.InvocationID = "other"
	if r.Matches(expected) {
		t.Fatal("accepted stale invocation")
	}
}

func TestVMResultRejectsCaseAliasesAndUnknownKeys(t *testing.T) {
	good, _ := json.Marshal(validVMResult())
	contradictory := strings.Replace(string(good), `"converterExitCode":0`, `"converterExitCode":17`, 1)
	for name, raw := range map[string]string{
		"exit-case-override":      strings.TrimSuffix(contradictory, "}") + `,"ConverterExitCode":0}`,
		"unknown-field":           strings.TrimSuffix(string(good), "}") + `,"unexpected":true}`,
		"alias-without-exact-key": strings.Replace(string(good), `"converterExitCode"`, `"ConverterExitCode"`, 1),
		"upper-case-outcome":      strings.TrimSuffix(string(good), "}") + `,"OUTCOME":"succeeded"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeVMResult([]byte(raw)); err == nil {
				t.Fatal("accepted non-exact v2 wire key")
			}
		})
	}
}

func TestDynamicSizesAndVersionBinding(t *testing.T) {
	for _, tc := range []struct {
		raw, requested, usable int64
		ok                     bool
	}{
		{12 << 30, 20 << 30, 20 << 30, true}, {10 << 30, 30 << 30, 30 << 30, true}, {21 << 30, 30 << 30, 30 << 30, true},
		{12 << 30, (12 << 30) - 512, 20 << 30, false}, {12 << 30, 12 << 30, 12 << 30, true}, {12 << 30, (12 << 30) + 512, 20 << 30, true},
		{12 << 30, 20 << 30, (12 << 30) - 512, false},
	} {
		r := validVMResult()
		r.SchemaVersion = 3
		r.Bytes = tc.raw
		r.PlannedBytes = tc.raw
		r.OutputBytes = tc.usable
		e := VMExpectation{StorageVersion: 2, RequestedBytes: tc.requested, InvocationID: r.InvocationID, RequestUID: r.RequestUID, AttemptSequence: r.AttemptSequence, SourceDigest: r.SourceDigest, PayloadSHA256: r.PayloadSHA256}
		if r.SizeMatches(e) != tc.ok {
			t.Fatalf("size policy: %+v", tc)
		}
		if !r.Matches(e) {
			t.Fatal("identity rejected")
		}
		r.SchemaVersion = 2
		if r.Matches(e) {
			t.Fatal("downgrade accepted")
		}
	}
	r := validVMResult()
	r.SchemaVersion = 3
	r.PlannedBytes = r.Bytes
	r.OutputBytes = 30 << 30
	data, _ := json.Marshal(r)
	if _, err := DecodeVMResult(data); err != nil {
		t.Fatal(err)
	}
	r.PlannedBytes = 0
	data, _ = json.Marshal(r)
	if _, err := DecodeVMResult(data); err == nil {
		t.Fatal("unknown plan succeeded")
	}
	r.Outcome = "failed"
	r.Category = "ConversionFailed"
	r.Stage = "converting"
	r.Bytes = 0
	r.SHA256 = ""
	r.ConverterExitCode = 1
	r.OutputBytes = 0
	data, _ = json.Marshal(r)
	if _, err := DecodeVMResult(data); err != nil {
		t.Fatal("pre-plan failure rejected", err)
	}
}
