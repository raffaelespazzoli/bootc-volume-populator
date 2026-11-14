package verify

import (
	"bytes"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

func TestApplianceIndependentReadback(t *testing.T) {
	disk := diskFixture()
	expected := protocol.ApplianceExpectation{InvocationID: "11111111-1111-1111-1111-111111111111", RequestUID: "request", WorkerUID: "22222222-2222-2222-2222-222222222222", AttemptSequence: 1, SourceDigest: "quay.io/example/os@sha256:" + hash(disk), RuntimeSHA256: hash(disk), RequestedBytes: int64(len(disk))}
	result := protocol.ApplianceResult{SchemaVersion: 4, InvocationID: expected.InvocationID, RequestUID: expected.RequestUID, WorkerUID: expected.WorkerUID, AttemptSequence: 1, SourceDigest: expected.SourceDigest, RuntimeSHA256: expected.RuntimeSHA256, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: int64(len(disk)), PlannedBytes: int64(len(disk)), OutputBytes: int64(len(disk)), SHA256: hash(disk)}
	for _, test := range []string{"valid", "stale-worker", "corrupt-disk", "short-slot", "failed-converter", "above-request"} {
		t.Run(test, func(t *testing.T) {
			r, e, output := result, expected, bytes.Clone(disk)
			switch test {
			case "stale-worker":
				e.WorkerUID = "33333333-3333-3333-3333-333333333333"
			case "corrupt-disk":
				output[80000] ^= 1
			case "failed-converter":
				r.Outcome = "failed"
				r.ConverterExitCode = 1
				r.Category = "ConversionFailed"
				r.Bytes = 0
				r.SHA256 = ""
			case "above-request":
				e.RequestedBytes = 512
			}
			slot, err := protocol.EncodeApplianceSlot(r)
			if err != nil {
				t.Fatal(err)
			}
			scratch := make([]byte, protocol.VMResultOffset+int64(len(slot)))
			copy(scratch[protocol.VMResultOffset:], slot)
			if test == "short-slot" {
				scratch = scratch[:len(scratch)-1]
			}
			got, err := ApplianceOutput(bytes.NewReader(scratch), bytes.NewReader(output), e)
			if test == "valid" {
				if err != nil || got != r {
					t.Fatal(got, err)
				}
			} else if err == nil {
				t.Fatal("invalid output accepted")
			}
		})
	}
}
