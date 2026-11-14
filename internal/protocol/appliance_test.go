package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func applianceResult() ApplianceResult {
	return ApplianceResult{SchemaVersion: 4, InvocationID: "12345678-1234-1234-1234-123456789abc", RequestUID: "request", WorkerUID: "12345678-1234-1234-1234-123456789def", AttemptSequence: 1, SourceDigest: "quay.io/example/os@sha256:" + strings.Repeat("a", 64), RuntimeSHA256: strings.Repeat("b", 64), ConverterExitCode: 0, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: 1048576, SHA256: strings.Repeat("c", 64), PlannedBytes: 1048576, OutputBytes: 2097152}
}

func TestApplianceResultCrossRuntime(t *testing.T) {
	r := applianceResult()
	data, _ := json.Marshal(r)
	if _, e := DecodeApplianceResult(data); e != nil {
		t.Fatal(e)
	}
	if _, e := DecodeVMResult(data); e == nil {
		t.Fatal("VM accepted appliance result")
	}
	slot, e := EncodeApplianceSlot(r)
	if e != nil {
		t.Fatal(e)
	}
	if got, e := DecodeApplianceSlot(slot); e != nil || got != r {
		t.Fatal(got, e)
	}
	if _, e := DecodeVMSlot(slot); e == nil {
		t.Fatal("VM accepted appliance slot")
	}
	for _, wire := range []string{
		strings.Replace(string(data), `"schemaVersion":4`, `"schemaVersion":3`, 1),
		strings.Replace(string(data), `"converterExitCode":0`, `"ConverterExitCode":0`, 1),
		strings.Replace(string(data), `"workerUid":`, `"other":`, 1),
		strings.Replace(string(data), `"bytes":1048576`, `"bytes":1048576,"bytes":1048576`, 1),
	} {
		if _, e := DecodeApplianceResult([]byte(wire)); e == nil {
			t.Fatal("accepted ambiguous wire")
		}
	}
	slot[len(slot)-1] = 1
	if _, e := DecodeApplianceSlot(slot); e == nil {
		t.Fatal("padding")
	}
}

func TestApplianceRejectsValidLegacyVMFrames(t *testing.T) {
	a := applianceResult()
	old := VMResult{SchemaVersion: 3, InvocationID: a.InvocationID, RequestUID: a.RequestUID, AttemptSequence: a.AttemptSequence, SourceDigest: a.SourceDigest, PayloadSHA256: a.RuntimeSHA256, Outcome: a.Outcome, Stage: a.Stage, Category: a.Category, Bytes: a.Bytes, SHA256: a.SHA256, PlannedBytes: a.PlannedBytes, OutputBytes: a.OutputBytes}
	data, _ := json.Marshal(old)
	if _, e := DecodeVMResult(data); e != nil {
		t.Fatal(e)
	}
	if _, e := DecodeApplianceResult(data); e == nil {
		t.Fatal("accepted legacy VM result")
	}
	slot, e := EncodeVMSlot(old)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := DecodeApplianceSlot(slot); e == nil {
		t.Fatal("accepted legacy VM slot")
	}
}
