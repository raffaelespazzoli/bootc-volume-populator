package verify

import (
	"io"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

// ApplianceOutput validates only the new slot and exact request/Pod identity.
// Capacity is checked separately against the independently opened backing device.
func ApplianceOutput(scratch io.ReaderAt, output io.ReaderAt, expected protocol.ApplianceExpectation) (protocol.ApplianceResult, error) {
	slot := make([]byte, protocol.VMResultSlotBytes)
	if _, e := scratch.ReadAt(slot, protocol.VMResultOffset); e != nil {
		return protocol.ApplianceResult{}, protocol.ErrInvalid
	}
	result, e := protocol.DecodeApplianceSlot(slot)
	if e != nil || !result.Matches(expected) {
		return protocol.ApplianceResult{}, protocol.ErrInvalid
	}
	if result.Outcome != "succeeded" {
		return result, ErrOutput
	}
	if result.ConverterExitCode != 0 || !result.SizeMatches(expected) {
		return result, ErrOutput
	}
	return result, Disk(output, result.Bytes, result.SHA256)
}
