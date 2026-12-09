package command

import (
	"encoding/json"
	"flag"
	"io"
	"os"
	"syscall"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/verify"
)

// RunVerify reads persisted output and writes one bounded result. It has no API client.
func RunVerify(args []string) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	scratchPath := fs.String("scratch", "/dev/scratch", "Read-only scratch block path")
	outputPath := fs.String("output", "/dev/output", "Read-only output block path")
	resultPath := fs.String("result", "/dev/termination-log", "Bounded result destination")
	expectation := fs.String("expectation", "", "Trusted invocation JSON")
	applianceExpectation := fs.String("appliance-expectation", "", "retired; always rejected")
	outputMode := fs.String("output-mode", "Block", "Block or Filesystem")
	outputBytes := fs.Int64("output-bytes", 0, "accepted output device or file capacity; zero is legacy Block only")
	if fs.Parse(args) != nil {
		return 1
	}
	if *applianceExpectation != "" {
		return 1
	}
	var expected protocol.VMExpectation
	if protocol.ValidateJSON([]byte(*expectation), 2048) != nil || json.Unmarshal([]byte(*expectation), &expected) != nil {
		return 1
	}
	r := protocol.VMResult{SchemaVersion: 2, InvocationID: expected.InvocationID, RequestUID: expected.RequestUID, AttemptSequence: expected.AttemptSequence, SourceDigest: expected.SourceDigest, PayloadSHA256: expected.PayloadSHA256, ConverterExitCode: 255, Outcome: "failed", Stage: "verifying", Category: "OutputVerificationFailed"}
	if expected.StorageVersion == 2 {
		r.SchemaVersion = 3
	}
	code := 1
	scratch, err := openBlock(*scratchPath)
	if err == nil {
		defer scratch.Close()
		output, e := openOutput(*outputPath, *outputMode, *outputBytes)
		if e == nil {
			defer output.Close()
			verified, e := verify.Output(scratch, output, expected)
			if e == protocol.ErrInvalid {
				return 1
			}
			if verified.SchemaVersion == 2 || verified.SchemaVersion == 3 {
				r, code = finalDecision(output, expected, verified, e)
			}
		}
	}
	data, err := json.Marshal(r)
	if err != nil || len(data) > protocol.MaxOutcomeBytes {
		if err != nil {
			_ = diag.Error(err, "verify result marshal failed")
		} else {
			diag.Note("verify result exceeds bounded size")
		}
		return 1
	}
	if err = os.WriteFile(*resultPath, data, 0600); err != nil {
		_ = diag.Error(err, "verify result write failed", "path", *resultPath)
		return 1
	}
	return code
}

func openBlock(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, diag.Error(err, "verify open block device failed", "path", path)
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
		_ = f.Close()
		diag.Note("verify block device shape rejected", "path", path)
		return nil, verify.ErrOutput
	}
	return f, nil
}

func openOutput(path, mode string, expectedBytes int64) (*os.File, error) {
	if mode == "Block" {
		f, err := openBlock(path)
		if err != nil {
			return nil, err
		}
		if expectedBytes > 0 {
			n, e := f.Seek(0, 2)
			if e != nil || n != expectedBytes {
				_ = f.Close()
				if e != nil {
					return nil, diag.Error(e, "verify block device capacity check failed", "path", path)
				}
				diag.Note("verify block device capacity mismatch", "path", path, "expectedBytes", expectedBytes)
				return nil, verify.ErrOutput
			}
			_, _ = f.Seek(0, 0)
		}
		return f, nil
	}
	if mode != "Filesystem" || path != "/output/disk.img" || expectedBytes < 0 {
		diag.Note("verify filesystem output path rejected", "path", path, "mode", mode)
		return nil, verify.ErrOutput
	}
	return openRegular(path, expectedBytes)
}

func openRegular(path string, expectedBytes int64) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, diag.Error(err, "verify open block device failed", "path", path)
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, diag.Error(err, "verify regular output stat failed", "path", path)
	}
	if !info.Mode().IsRegular() || (expectedBytes > 0 && info.Size() != expectedBytes) {
		_ = f.Close()
		diag.Note("verify regular output shape rejected", "path", path)
		return nil, verify.ErrOutput
	}
	return f, nil
}

func finalDecision(output *os.File, expected protocol.VMExpectation, r protocol.VMResult, verificationErr error) (protocol.VMResult, int) {
	if expected.StorageVersion == 2 && r.PlannedBytes > 0 {
		capacity, err := output.Seek(0, 2)
		if err != nil || capacity != r.OutputBytes || r.Outcome == "succeeded" && capacity < r.PlannedBytes {
			r.Outcome = "failed"
			r.Category = "OutputVerificationFailed"
			return r, 1
		}
	}
	if verificationErr != nil {
		if r.Outcome == "succeeded" {
			r.Outcome = "failed"
			r.Category = "OutputVerificationFailed"
		}
		return r, 1
	}
	return r, 0
}
