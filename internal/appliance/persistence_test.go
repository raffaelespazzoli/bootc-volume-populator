package appliance

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

type faultSlot struct {
	data  []byte
	fault string
	steps []string
}

func (f *faultSlot) WriteAt(p []byte, off int64) (int, error) {
	f.steps = append(f.steps, "write")
	if f.fault == "short-write" {
		copy(f.data[off:], p[:10])
		return 10, nil
	}
	return copy(f.data[off:], p), nil
}
func (f *faultSlot) Sync() error {
	f.steps = append(f.steps, "sync")
	if f.fault == "flush" {
		return errors.New("injected")
	}
	return nil
}
func (f *faultSlot) ReadAt(p []byte, off int64) (int, error) {
	f.steps = append(f.steps, "read")
	n := copy(p, f.data[off:])
	if f.fault == "corrupt-read" {
		p[0] ^= 1
	}
	if f.fault == "short-read" {
		return 10, io.ErrUnexpectedEOF
	}
	return n, nil
}
func TestResultPublicationRequiresExactWriteFlushReadback(t *testing.T) {
	r := protocol.ApplianceResult{SchemaVersion: 4, InvocationID: "11111111-1111-1111-1111-111111111111", RequestUID: "request", WorkerUID: "22222222-2222-2222-2222-222222222222", AttemptSequence: 1, SourceDigest: "quay.io/example/os@sha256:" + strings.Repeat("a", 64), RuntimeSHA256: strings.Repeat("b", 64), ConverterExitCode: 1, Outcome: "failed", Stage: "converting", Category: "ConversionFailed"}
	for _, fault := range []string{"", "short-write", "flush", "corrupt-read", "short-read"} {
		t.Run(fault, func(t *testing.T) {
			slot := &faultSlot{data: make([]byte, protocol.VMResultOffset+protocol.VMResultSlotBytes), fault: fault}
			e := persistResult(slot, r)
			if fault == "" {
				if e != nil || strings.Join(slot.steps, ",") != "write,sync,read" {
					t.Fatal(slot.steps, e)
				}
			} else if e == nil {
				t.Fatal("accepted interrupted result publication")
			}
		})
	}
}

type failingOutput struct {
	*os.File
	flush           bool
	flushed         bool
	readBeforeFlush bool
}

func (f *failingOutput) Sync() error {
	f.flushed = true
	if f.flush {
		return errors.New("injected flush error")
	}
	return f.File.Sync()
}
func (f *failingOutput) ReadAt(p []byte, off int64) (int, error) {
	if !f.flushed {
		f.readBeforeFlush = true
	}
	return f.File.ReadAt(p, off)
}
func TestOutputFlushFailureAndCancellationDoNotSucceed(t *testing.T) {
	for _, fault := range []string{"flush", "cancel", "corrupt-gpt"} {
		t.Run(fault, func(t *testing.T) {
			file, e := os.CreateTemp(t.TempDir(), "disk")
			if e != nil {
				t.Fatal(e)
			}
			defer file.Close()
			if e = file.Truncate(1048576); e != nil {
				t.Fatal(e)
			}
			output := &failingOutput{File: file, flush: fault == "flush"}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if fault == "cancel" {
				cancel()
			}
			e = copyVerifiedArtifact(ctx, bytes.NewReader(make([]byte, 1048576)), output, 1048576, 1048576, strings.Repeat("a", 64))
			if e == nil || output.readBeforeFlush {
				t.Fatal("unsafe output success/order", e)
			}
			if fault == "cancel" && output.flushed {
				t.Fatal("continued after cancelled copy")
			}
		})
	}
}

func TestFilesystemOutputExclusiveCapacityAndConsumerMode(t *testing.T) {
	directory := t.TempDir()
	file, e := createFilesystemOutput(directory, 1048576)
	if e != nil {
		t.Fatal(e)
	}
	info, e := file.Stat()
	file.Close()
	if e != nil || info.Size() != 1048576 || info.Mode().Perm() != 0666 {
		t.Fatal(info, e)
	}
	if _, e = createFilesystemOutput(directory, 2097152); e == nil {
		t.Fatal("reused an existing output")
	}
	info, _ = os.Stat(filepath.Join(directory, "disk.img"))
	if info.Size() != 1048576 {
		t.Fatal("mutated existing disk")
	}
	other := t.TempDir()
	sentinel := filepath.Join(other, "sentinel")
	if e = os.WriteFile(sentinel, []byte("retained"), 0600); e != nil {
		t.Fatal(e)
	}
	target := t.TempDir()
	if e = os.Symlink(sentinel, filepath.Join(target, "disk.img")); e != nil {
		t.Fatal(e)
	}
	if _, e = createFilesystemOutput(target, 1048576); e == nil {
		t.Fatal("followed output symlink")
	}
	data, _ := os.ReadFile(sentinel)
	if string(data) != "retained" {
		t.Fatal("changed unrelated file")
	}
}
