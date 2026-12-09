// Package verify validates persistent raw disk bytes without mounting or modifying them.
package verify

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"io"
	"sort"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

// ErrOutput is safe for termination results; raw device errors are not propagated.
var ErrOutput = errors.New("OutputVerificationFailed")

func rejectOutput(detail string) error {
	diag.Note("disk output verification failed", "detail", detail)
	return ErrOutput
}

// Disk validates both GPT copies, protective MBR, partition bounds and exact-length SHA256.
func Disk(r io.ReaderAt, size int64, expectedHash string) error {
	if size < 1048576 || size%512 != 0 {
		return rejectOutput("layout or digest")
	}
	read := func(offset int64, n int) ([]byte, error) {
		b := make([]byte, n)
		_, e := r.ReadAt(b, offset)
		if e != nil {
			return nil, ErrOutput
		}
		return b, nil
	}
	mbr, e := read(0, 512)
	if e != nil || !bytes.Equal(mbr[510:512], []byte{0x55, 0xaa}) {
		return rejectOutput("layout or digest")
	}
	populated := 0
	for off := 446; off < 510; off += 16 {
		p := mbr[off : off+16]
		if bytes.Equal(p, make([]byte, 16)) {
			continue
		}
		populated++
		if p[0] != 0 || p[4] != 0xee || binary.LittleEndian.Uint32(p[8:12]) != 1 || uint64(binary.LittleEndian.Uint32(p[12:16])) != min(uint64(size/512-1), uint64(0xffffffff)) {
			return rejectOutput("layout or digest")
		}
	}
	if populated != 1 {
		return rejectOutput("layout or digest")
	}
	header := func(lba int64) ([]byte, error) {
		b, e := read(lba*512, 512)
		if e != nil || string(b[:8]) != "EFI PART" {
			return nil, ErrOutput
		}
		n := binary.LittleEndian.Uint32(b[12:16])
		if n < 92 || n > 512 {
			return nil, ErrOutput
		}
		h := bytes.Clone(b[:n])
		want := binary.LittleEndian.Uint32(h[16:20])
		clear(h[16:20])
		if crc32.ChecksumIEEE(h) != want {
			return nil, ErrOutput
		}
		return b, nil
	}
	primary, e := header(1)
	if e != nil {
		return e
	}
	u64 := func(b []byte, off int) uint64 { return binary.LittleEndian.Uint64(b[off : off+8]) }
	u32 := func(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off : off+4]) }
	backup, first, last := u64(primary, 32), u64(primary, 40), u64(primary, 48)
	if u64(primary, 24) != 1 || backup != uint64(size/512-1) || first <= 1 || first > last || last >= backup {
		return rejectOutput("layout or digest")
	}
	secondary, e := header(int64(backup))
	if e != nil {
		return e
	}
	if u64(secondary, 24) != backup || u64(secondary, 32) != 1 || u64(secondary, 40) != first || u64(secondary, 48) != last || !bytes.Equal(secondary[56:72], primary[56:72]) || !bytes.Equal(secondary[8:16], primary[8:16]) || !bytes.Equal(secondary[80:92], primary[80:92]) {
		return rejectOutput("layout or digest")
	}
	var tables [][]byte
	for i, h := range [][]byte{primary, secondary} {
		lba, count, entrySize := u64(h, 72), u32(h, 80), u32(h, 84)
		if count < 1 || count > 4096 || entrySize < 128 || entrySize > 4096 || entrySize%128 != 0 {
			return rejectOutput("layout or digest")
		}
		length := uint64(count) * uint64(entrySize)
		if lba > uint64(size/512) || length > uint64(size) || lba*512 > uint64(size)-length {
			return rejectOutput("layout or digest")
		}
		end := lba*512 + length
		if i == 0 && (lba < 2 || end > first*512) || i == 1 && (lba <= last || end > backup*512) {
			return rejectOutput("layout or digest")
		}
		table, e := read(int64(lba*512), int(length))
		if e != nil || crc32.ChecksumIEEE(table) != u32(h, 88) {
			return rejectOutput("layout or digest")
		}
		tables = append(tables, table)
	}
	if !bytes.Equal(tables[0], tables[1]) {
		return rejectOutput("layout or digest")
	}
	var ranges [][2]uint64
	entrySize := int(u32(primary, 84))
	for off := 0; off < len(tables[0]); off += entrySize {
		p := tables[0][off : off+entrySize]
		if bytes.Equal(p[:16], make([]byte, 16)) {
			continue
		}
		start, end := u64(p, 32), u64(p, 40)
		if start < first || start > end || end > last {
			return rejectOutput("layout or digest")
		}
		ranges = append(ranges, [2]uint64{start, end})
	}
	if len(ranges) < 2 {
		return rejectOutput("layout or digest")
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i][0] < ranges[j][0] })
	for i := 1; i < len(ranges); i++ {
		if ranges[i][0] <= ranges[i-1][1] {
			return rejectOutput("layout or digest")
		}
	}
	h := sha256.New()
	if n, e := io.Copy(h, io.NewSectionReader(r, 0, size)); e != nil || n != size || hex.EncodeToString(h.Sum(nil)) != expectedHash {
		return rejectOutput("layout or digest")
	}
	return nil
}

// Output reads only the reserved scratch slot and the expected artifact bytes.
func Output(scratch, output io.ReaderAt, expected protocol.VMExpectation) (protocol.VMResult, error) {
	slot := make([]byte, protocol.VMResultSlotBytes)
	if _, err := scratch.ReadAt(slot, protocol.VMResultOffset); err != nil {
		return protocol.VMResult{}, protocol.ErrInvalid
	}
	r, err := protocol.DecodeVMSlot(slot)
	if err != nil || !r.Matches(expected) {
		return protocol.VMResult{}, protocol.ErrInvalid
	}
	if r.Outcome != "succeeded" || r.ConverterExitCode != 0 {
		return r, ErrOutput
	}
	if !r.SizeMatches(expected) {
		return r, ErrOutput
	}
	if err = Disk(output, r.Bytes, r.SHA256); err != nil {
		return r, diag.Error(err, "persisted disk artifact verification failed")
	}
	return r, nil
}
