// verifier independently reads VM scratch/result and output after writer cessation.
package main

import (
	"encoding/json"
	"flag"
	"os"
	"syscall"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/verify"
)

func openBlock(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, verify.ErrOutput
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
		_ = f.Close()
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
				return nil, verify.ErrOutput
			}
			_, _ = f.Seek(0, 0)
		}
		return f, nil
	}
	if mode != "Filesystem" || path != "/output/disk.img" || expectedBytes < 0 {
		return nil, verify.ErrOutput
	}
	return openRegular(path, expectedBytes)
}

func openRegular(path string, expectedBytes int64) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, verify.ErrOutput
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || (expectedBytes > 0 && info.Size() != expectedBytes) {
		_ = f.Close()
		return nil, verify.ErrOutput
	}
	return f, nil
}

func run() int {
	scratchPath := flag.String("scratch", "/dev/scratch", "Read-only scratch block path")
	outputPath := flag.String("output", "/dev/output", "Read-only output block path")
	resultPath := flag.String("result", "/dev/termination-log", "Bounded result destination")
	expectation := flag.String("expectation", "", "Trusted invocation JSON")
	applianceExpectation := flag.String("appliance-expectation", "", "Trusted appliance invocation JSON")
	outputMode := flag.String("output-mode", "Block", "Block or Filesystem")
	outputBytes := flag.Int64("output-bytes", 0, "accepted output device or file capacity; zero is legacy Block only")
	flag.Parse()
	if *applianceExpectation != "" {
		if *expectation != "" {
			return 1
		}
		return runAppliance(*scratchPath, *outputPath, *resultPath, *applianceExpectation, *outputMode)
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
		return 1
	}
	if err = os.WriteFile(*resultPath, data, 0600); err != nil {
		return 1
	}
	return code
}

// finalDecision binds reported usable capacity to the independently opened backing file/device.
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

func main() { os.Exit(run()) }
