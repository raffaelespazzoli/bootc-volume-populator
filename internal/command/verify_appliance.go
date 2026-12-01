package command

import (
	"encoding/json"
	"os"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/verify"
)

func runAppliance(scratchPath, outputPath, resultPath, wire, mode string) int {
	var expected protocol.ApplianceExpectation
	if protocol.ValidateJSON([]byte(wire), 2048) != nil || json.Unmarshal([]byte(wire), &expected) != nil {
		return 1
	}
	scratch, e := openBlock(scratchPath)
	if e != nil {
		return 1
	}
	defer scratch.Close()
	output, e := openOutput(outputPath, mode, 0)
	if e != nil {
		return 1
	}
	defer output.Close()
	result, e := verify.ApplianceOutput(scratch, output, expected)
	if e == protocol.ErrInvalid {
		return 1
	}
	if result.SchemaVersion != 4 {
		return 1
	}
	code := 0
	if e != nil {
		code = 1
	}
	if result.PlannedBytes > 0 {
		capacity, err := output.Seek(0, 2)
		if err != nil || capacity != result.OutputBytes || result.Outcome == "succeeded" && capacity < result.PlannedBytes {
			result.Outcome = "failed"
			result.Category = "OutputVerificationFailed"
			code = 1
		}
	}
	if code != 0 && result.Outcome == "succeeded" {
		result.Outcome = "failed"
		result.Category = "OutputVerificationFailed"
	}
	data, e := json.Marshal(result)
	if e != nil || len(data) > protocol.MaxOutcomeBytes || os.WriteFile(resultPath, data, 0600) != nil {
		return 1
	}
	return code
}
