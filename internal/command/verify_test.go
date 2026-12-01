package command

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

func TestOpenBlockRejectsFilesAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("not a device"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, link, filepath.Join(dir, "missing")} {
		if f, err := openBlock(path); err == nil {
			f.Close()
			t.Fatalf("accepted non-block path %s", path)
		}
	}
}

func TestRegularOutputRejectsSymlinkAndWrongCapacity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "disk.img")
	if err := os.WriteFile(path, []byte("raw"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := openRegular(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []string{link, dir, filepath.Join(dir, "missing")} {
		if f, err := openRegular(candidate, 3); err == nil {
			f.Close()
			t.Fatal("unsafe file accepted")
		}
	}
	if f, err := openRegular(path, 4); err == nil {
		f.Close()
		t.Fatal("changed capacity accepted")
	}
	if f, err := openOutput(path, "Filesystem", 3); err == nil {
		f.Close()
		t.Fatal("non-contract output path accepted")
	}
}

func TestRegularOutputRejectsFIFOWithoutWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if f, err := openRegular(path, 3); err == nil {
		f.Close()
		t.Fatal("FIFO accepted")
	}
}

func TestFinalDecisionChecksActualFileCapacity(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Truncate(2 << 20); err != nil {
		t.Fatal(err)
	}
	e := protocol.VMExpectation{StorageVersion: 2, RequestedBytes: 3 << 20}
	r := protocol.VMResult{SchemaVersion: 3, Outcome: "succeeded", Category: "Success", Bytes: 1 << 20, PlannedBytes: 1 << 20, OutputBytes: 2 << 20}
	for _, capacity := range []int64{2 << 20, 3 << 20} {
		r.OutputBytes = capacity
		result, exit := finalDecision(f, e, r, nil)
		if capacity == 2<<20 && (exit != 0 || result.Outcome != "succeeded") || capacity != 2<<20 && (exit != 1 || result.Outcome != "failed" || result.Category != "OutputVerificationFailed") {
			t.Fatalf("capacity %d: %+v exit%d", capacity, result, exit)
		}
	}
}
