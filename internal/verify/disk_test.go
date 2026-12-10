package verify

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"io"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

// encodeVMSlot packs a VMResult for DecodeVMSlot tests (product encoder removed).
func encodeVMSlot(r protocol.VMResult) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	slot := make([]byte, protocol.VMResultSlotBytes)
	copy(slot, []byte("BOOTCRESULTV2\x00\x00\x00"))
	binary.LittleEndian.PutUint32(slot[16:20], uint32(len(data)))
	copy(slot[20:], data)
	return slot, nil
}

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
	slot, err := encodeVMSlot(r)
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
	slot, err = encodeVMSlot(r)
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

func TestDynamicOutputVerifiesPlanAndRejectsStaleOrForgedSize(t *testing.T) {
	disk := diskFixture()
	n := int64(len(disk))
	e := protocol.VMExpectation{StorageVersion: 2, RequestedBytes: n + 512, InvocationID: "12345678-1234-1234-1234-123456789abc", RequestUID: "request", AttemptSequence: 1, SourceDigest: "quay.io/example/source@sha256:" + hash(disk), PayloadSHA256: hash(disk)}
	r := protocol.VMResult{SchemaVersion: 3, InvocationID: e.InvocationID, RequestUID: e.RequestUID, AttemptSequence: 1, SourceDigest: e.SourceDigest, PayloadSHA256: e.PayloadSHA256, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: n, PlannedBytes: n, OutputBytes: n + 512, SHA256: hash(disk)}
	for _, kind := range []string{"valid", "stale", "requested-too-small", "forged-bytes", "hash"} {
		testResult, testExpected := r, e
		switch kind {
		case "stale":
			testExpected.InvocationID = "12345678-1234-1234-1234-123456789abd"
		case "requested-too-small":
			testExpected.RequestedBytes = n - 512
		case "forged-bytes":
			testResult.Bytes = n + 512
			testResult.PlannedBytes = n + 512
		case "hash":
			testResult.SHA256 = strings.Repeat("a", 64)
		}
		slot, err := encodeVMSlot(testResult)
		if err != nil {
			t.Fatal(err)
		}
		scratch := make([]byte, protocol.VMResultOffset+protocol.VMResultSlotBytes)
		copy(scratch[protocol.VMResultOffset:], slot)
		_, err = Output(bytes.NewReader(scratch), bytes.NewReader(disk), testExpected)
		if (err == nil) != (kind == "valid") {
			t.Fatalf("%s: %v", kind, err)
		}
	}
}

// sparseMetadata serves only GPT metadata and stops at the first hash read.
// This checks full-width LBA addressing without allocating or hashing terabytes.
type sparseMetadata struct {
	chunks      map[int64][]byte
	hashReached bool
	reads       int
}

func (s *sparseMetadata) ReadAt(p []byte, off int64) (int, error) {
	s.reads++
	if len(p) > 16384 {
		s.hashReached = true
		return 0, io.EOF
	}
	b, ok := s.chunks[off]
	if !ok || len(b) < len(p) {
		return 0, io.EOF
	}
	copy(p, b)
	return len(p), nil
}
func TestGPTBackupBeyondProtectiveMBRWidth(t *testing.T) {
	for _, size := range []int64{(1 << 41) - 512, 1 << 41, (1 << 41) + 512} {
		for _, clamped := range []bool{false, true} {
			disk := diskFixture()
			last := uint64(size/512 - 1)
			primary := bytes.Clone(disk[512:1024])
			secondary := bytes.Clone(disk[len(disk)-512:])
			table := bytes.Clone(disk[1024 : 1024+16384])
			mbr := bytes.Clone(disk[:512])
			binary.LittleEndian.PutUint32(mbr[458:], uint32(min(last, uint64(0xffffffff))))
			backup := last
			if clamped {
				backup = min(last, uint64(0xffffffff))
			}
			binary.LittleEndian.PutUint64(primary[32:], backup)
			binary.LittleEndian.PutUint64(secondary[24:], last)
			binary.LittleEndian.PutUint64(secondary[72:], last-32)
			for _, h := range [][]byte{primary, secondary} {
				clear(h[16:20])
				binary.LittleEndian.PutUint32(h[16:], crc32.ChecksumIEEE(h[:92]))
			}
			reader := &sparseMetadata{chunks: map[int64][]byte{0: mbr, 512: primary, 1024: table, int64(last) * 512: secondary, int64(last-32) * 512: table}}
			if err := Disk(reader, size, strings.Repeat("a", 64)); err != ErrOutput {
				t.Fatal(err)
			}
			wantHash := !clamped || last <= 0xffffffff
			if reader.hashReached != wantHash || reader.reads > 8 {
				t.Fatalf("size%d clamped%v reads%d hash%v", size, clamped, reader.reads, reader.hashReached)
			}
		}
	}
}
