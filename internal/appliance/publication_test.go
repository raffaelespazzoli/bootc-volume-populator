package appliance

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/verify"
)

func diskFixture() []byte {
	b := make([]byte, 1048576)
	b[510] = 0x55
	b[511] = 0xaa
	b[450] = 0xee
	binary.LittleEndian.PutUint32(b[454:], 1)
	binary.LittleEndian.PutUint32(b[458:], 2047)
	table := make([]byte, 128*128)
	for i, extent := range [][2]uint64{{34, 100}, {101, 2014}} {
		p := table[i*128:]
		p[0] = byte(i + 1)
		binary.LittleEndian.PutUint64(p[32:], extent[0])
		binary.LittleEndian.PutUint64(p[40:], extent[1])
	}
	copy(b[1024:], table)
	copy(b[2015*512:], table)
	for _, cfg := range [][3]uint64{{1, 2047, 2}, {2047, 1, 2015}} {
		h := b[cfg[0]*512 : cfg[0]*512+512]
		copy(h, "EFI PART")
		binary.LittleEndian.PutUint32(h[8:], 0x10000)
		binary.LittleEndian.PutUint32(h[12:], 92)
		binary.LittleEndian.PutUint64(h[24:], cfg[0])
		binary.LittleEndian.PutUint64(h[32:], cfg[1])
		binary.LittleEndian.PutUint64(h[40:], 34)
		binary.LittleEndian.PutUint64(h[48:], 2014)
		h[56] = 1
		binary.LittleEndian.PutUint64(h[72:], cfg[2])
		binary.LittleEndian.PutUint32(h[80:], 128)
		binary.LittleEndian.PutUint32(h[84:], 128)
		binary.LittleEndian.PutUint32(h[88:], crc32.ChecksumIEEE(table))
		binary.LittleEndian.PutUint32(h[16:], crc32.ChecksumIEEE(h[:92]))
	}
	return b
}
func hash(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

func TestPublicationFailureCannotAuthorizeGuestPoweroff(t *testing.T) {
	disk := diskFixture()
	e := protocol.ApplianceExpectation{InvocationID: "11111111-1111-1111-1111-111111111111", RequestUID: "request", WorkerUID: "22222222-2222-2222-2222-222222222222", AttemptSequence: 1, SourceDigest: "quay.io/example/os@sha256:" + strings.Repeat("a", 64), RuntimeSHA256: strings.Repeat("b", 64), RequestedBytes: int64(len(disk))}
	r := protocol.ApplianceResult{SchemaVersion: 4, InvocationID: e.InvocationID, RequestUID: e.RequestUID, WorkerUID: e.WorkerUID, AttemptSequence: 1, SourceDigest: e.SourceDigest, RuntimeSHA256: e.RuntimeSHA256, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: int64(len(disk)), PlannedBytes: int64(len(disk)), OutputBytes: int64(len(disk)), SHA256: hash(disk)}
	for _, fault := range []string{"flush", "corrupt-read", "short-read"} {
		t.Run(fault, func(t *testing.T) {
			slot := &faultSlot{data: make([]byte, protocol.VMResultOffset+protocol.VMResultSlotBytes), fault: fault}
			if err := commitGuestResult(slot, r); err == nil || err == ErrConversionFailed {
				t.Fatal("publication failure authorized shutdown", err)
			}
			got, err := verify.ApplianceOutput(bytes.NewReader(slot.data), bytes.NewReader(disk), e)
			if err != nil || got.Outcome != "succeeded" {
				t.Fatal("proof not reproduced", got, err)
			}
			t.Log("publication failed but independent verifier accepted retained success")
		})
	}
}

func TestCommittedResultClassifiesConversionOutcome(t *testing.T) {
	for _, outcome := range []string{"succeeded", "failed"} {
		r := protocol.ApplianceResult{SchemaVersion: 4, InvocationID: "11111111-1111-1111-1111-111111111111", RequestUID: "request", WorkerUID: "22222222-2222-2222-2222-222222222222", AttemptSequence: 1, SourceDigest: "quay.io/example/os@sha256:" + strings.Repeat("a", 64), RuntimeSHA256: strings.Repeat("b", 64), Outcome: outcome, Stage: "verifying", Category: "Success", Bytes: 1048576, PlannedBytes: 1048576, OutputBytes: 1048576, SHA256: strings.Repeat("c", 64)}
		if outcome == "failed" {
			r.ConverterExitCode = 1
			r.Category = "ConversionFailed"
			r.Bytes = 0
			r.SHA256 = ""
		}
		slot := &faultSlot{data: make([]byte, protocol.VMResultOffset+protocol.VMResultSlotBytes)}
		err := commitGuestResult(slot, r)
		if outcome == "succeeded" && err != nil || outcome == "failed" && err != ErrConversionFailed {
			t.Fatal(outcome, err)
		}
		if strings.Join(slot.steps, ",") != "write,sync,read" {
			t.Fatal(slot.steps)
		}
	}
}

func TestFailedStagesPersistInResultSlot(t *testing.T) {
	for _, stage := range []string{"pulling", "converting", "verifying"} {
		t.Run(stage, func(t *testing.T) {
			r := protocol.ApplianceResult{SchemaVersion: 4, InvocationID: "11111111-1111-1111-1111-111111111111", RequestUID: "request", WorkerUID: "22222222-2222-2222-2222-222222222222", AttemptSequence: 1, SourceDigest: "quay.io/example/os@sha256:" + strings.Repeat("a", 64), RuntimeSHA256: strings.Repeat("b", 64), Outcome: "failed", Stage: stage, Category: "ConversionFailed", ConverterExitCode: 17}
			slot := &faultSlot{data: make([]byte, protocol.VMResultOffset+protocol.VMResultSlotBytes)}
			if err := commitGuestResult(slot, r); err != ErrConversionFailed {
				t.Fatal(err)
			}
			raw := slot.data[protocol.VMResultOffset:]
			length := binary.LittleEndian.Uint32(raw[16:20])
			got, err := protocol.DecodeApplianceResult(raw[20 : 20+length])
			if err != nil || got.Stage != stage || got.Outcome != "failed" || got.ConverterExitCode != 17 || got.Category != "ConversionFailed" {
				t.Fatalf("persisted failure: %+v %v", got, err)
			}
		})
	}
}
