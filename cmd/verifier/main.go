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
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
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
func run() int {
	scratchPath := flag.String("scratch", "/dev/scratch", "Read-only scratch block path")
	outputPath := flag.String("output", "/dev/output", "Read-only output block path")
	resultPath := flag.String("result", "/dev/termination-log", "Bounded result destination")
	expectation := flag.String("expectation", "", "Trusted invocation JSON")
	flag.Parse()
	var expected protocol.VMExpectation
	if protocol.ValidateJSON([]byte(*expectation), 2048) != nil || json.Unmarshal([]byte(*expectation), &expected) != nil {
		return 1
	}
	r := protocol.VMResult{SchemaVersion: 2, InvocationID: expected.InvocationID, RequestUID: expected.RequestUID, AttemptSequence: expected.AttemptSequence, SourceDigest: expected.SourceDigest, PayloadSHA256: expected.PayloadSHA256, ConverterExitCode: 255, Outcome: "failed", Stage: "verifying", Category: "OutputVerificationFailed"}
	code := 1
	scratch, err := openBlock(*scratchPath)
	if err == nil {
		defer scratch.Close()
		output, e := openBlock(*outputPath)
		if e == nil {
			defer output.Close()
			verified, e := verify.Output(scratch, output, expected)
			if e == protocol.ErrInvalid {
				return 1
			}
			if verified.SchemaVersion == 2 {
				r = verified
				if e != nil && r.Outcome == "succeeded" {
					r.Outcome = "failed"
					r.Category = "OutputVerificationFailed"
				}
			}
			if e == nil {
				code = 0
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
func main() { os.Exit(run()) }
