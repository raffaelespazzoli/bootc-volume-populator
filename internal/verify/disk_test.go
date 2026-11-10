package verify

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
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
func TestDiskRejectsCorruptionAndTruncation(t *testing.T) {
	good := diskFixture()
	if err := Disk(bytes.NewReader(good), int64(len(good)), hash(good)); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func([]byte) []byte{
		"protective-type":     func(b []byte) []byte { b[450] = 0x83; return b },
		"protective-coverage": func(b []byte) []byte { b[458] = 0; return b },
		"primary-header":      func(b []byte) []byte { b[512+56] ^= 1; return b },
		"backup-header":       func(b []byte) []byte { b[len(b)-512+56] ^= 1; return b },
		"table":               func(b []byte) []byte { b[1024+12] ^= 1; return b },
		"data":                func(b []byte) []byte { b[512*100] ^= 1; return b },
		"short":               func(b []byte) []byte { return b[:len(b)-512] },
	} {
		t.Run(name, func(t *testing.T) {
			if err := Disk(bytes.NewReader(mutate(bytes.Clone(good))), int64(len(good)), hash(good)); err == nil {
				t.Fatal("accepted bad disk")
			}
		})
	}
}
func TestOutputBindsSlotAndRejectsFailedConverter(t *testing.T) {
	disk := diskFixture()
	e := protocol.VMExpectation{InvocationID: "12345678-1234-1234-1234-123456789abc", RequestUID: "request", AttemptSequence: 1, SourceDigest: "quay.io/example/source@sha256:" + hash(disk), PayloadSHA256: hash(disk), ArtifactBytes: int64(len(disk))}
	r := protocol.VMResult{SchemaVersion: 2, InvocationID: e.InvocationID, RequestUID: e.RequestUID, AttemptSequence: e.AttemptSequence, SourceDigest: e.SourceDigest, PayloadSHA256: e.PayloadSHA256, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: e.ArtifactBytes, SHA256: hash(disk)}
	scratch := make([]byte, protocol.VMResultOffset+protocol.VMResultSlotBytes)
	slot, err := protocol.EncodeVMSlot(r)
	if err != nil {
		t.Fatal(err)
	}
	copy(scratch[protocol.VMResultOffset:], slot)
	if _, err := Output(bytes.NewReader(scratch), bytes.NewReader(disk), e); err != nil {
		t.Fatal(err)
	}
	stale := e
	stale.RequestUID = "other"
	if _, err := Output(bytes.NewReader(scratch), bytes.NewReader(disk), stale); err == nil {
		t.Fatal("stale slot accepted")
	}
	r.Outcome = "failed"
	r.Category = "ConversionFailed"
	r.ConverterExitCode = 1
	r.Bytes = 0
	r.SHA256 = ""
	slot, err = protocol.EncodeVMSlot(r)
	if err != nil {
		t.Fatal(err)
	}
	copy(scratch[protocol.VMResultOffset:], slot)
	if observed, err := Output(bytes.NewReader(scratch), bytes.NewReader(disk), e); err != ErrOutput || observed.ConverterExitCode != 1 || observed.Category != "ConversionFailed" {
		t.Fatalf("failure identity/result lost: %+v %v", observed, err)
	}
}

func TestOutputRejectsExitCaseOverrideEvenWithValidDiskAndHash(t *testing.T) {
	disk := diskFixture()
	e := protocol.VMExpectation{InvocationID: "12345678-1234-1234-1234-123456789abc", RequestUID: "request", AttemptSequence: 1, SourceDigest: "quay.io/example/source@sha256:" + hash(disk), PayloadSHA256: hash(disk), ArtifactBytes: int64(len(disk))}
	r := protocol.VMResult{SchemaVersion: 2, InvocationID: e.InvocationID, RequestUID: e.RequestUID, AttemptSequence: 1, SourceDigest: e.SourceDigest, PayloadSHA256: e.PayloadSHA256, ConverterExitCode: 17, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: e.ArtifactBytes, SHA256: hash(disk)}
	data, _ := json.Marshal(r)
	data = []byte(strings.TrimSuffix(string(data), "}") + `,"ConverterExitCode":0}`)
	scratch := make([]byte, protocol.VMResultOffset+protocol.VMResultSlotBytes)
	slot := scratch[protocol.VMResultOffset:]
	copy(slot, []byte("BOOTCRESULTV2\x00\x00\x00"))
	binary.LittleEndian.PutUint32(slot[16:20], uint32(len(data)))
	copy(slot[20:], data)
	if _, err := Output(bytes.NewReader(scratch), bytes.NewReader(disk), e); err != protocol.ErrInvalid {
		t.Fatalf("contradictory exit alias escaped the wire boundary: %v", err)
	}
}

// Recompute checksums so these cases specifically exercise structural validation.
func reseal(b []byte) {
	for _, lba := range []int{1, 2047} {
		h := b[lba*512 : lba*512+512]
		tableLBA := int(binary.LittleEndian.Uint64(h[72:]))
		n := int(binary.LittleEndian.Uint32(h[80:])) * int(binary.LittleEndian.Uint32(h[84:]))
		if tableLBA*512+n <= len(b) {
			binary.LittleEndian.PutUint32(h[88:], crc32.ChecksumIEEE(b[tableLBA*512:tableLBA*512+n]))
		}
		clear(h[16:20])
		binary.LittleEndian.PutUint32(h[16:], crc32.ChecksumIEEE(h[:92]))
	}
}
func TestDiskStructuralRejectionWithMatchingHash(t *testing.T) {
	for name, mutate := range map[string]func([]byte){
		"overlap": func(b []byte) {
			for _, start := range []int{2 * 512, 2015 * 512} {
				binary.LittleEndian.PutUint64(b[start+128+32:], 99)
			}
		},
		"outside-usable": func(b []byte) {
			for _, start := range []int{2 * 512, 2015 * 512} {
				binary.LittleEndian.PutUint64(b[start+128+40:], 2015)
			}
		},
		"different-tables":  func(b []byte) { binary.LittleEndian.PutUint64(b[2015*512+128+32:], 102) },
		"wrong-primary-lba": func(b []byte) { binary.LittleEndian.PutUint64(b[512+24:], 2) },
		"wrong-backup-lba":  func(b []byte) { binary.LittleEndian.PutUint64(b[2047*512+24:], 2046) },
		"table-overlaps-data": func(b []byte) {
			binary.LittleEndian.PutUint64(b[512+40:], 33)
			binary.LittleEndian.PutUint64(b[2047*512+40:], 33)
		},
		"wrong-mbr-coverage": func(b []byte) { binary.LittleEndian.PutUint32(b[458:], 2046) },
	} {
		t.Run(name, func(t *testing.T) {
			b := diskFixture()
			mutate(b)
			reseal(b)
			if err := Disk(bytes.NewReader(b), int64(len(b)), hash(b)); err == nil {
				t.Fatal("accepted malformed GPT with self-consistent hash")
			}
		})
	}
}
