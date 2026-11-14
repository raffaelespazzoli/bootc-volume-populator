package appliance

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/verify"
)

// ErrConversionFailed means a failed conversion result was durably published.
// Other errors do not authorize intentional guest shutdown.
var ErrConversionFailed = errors.New("conversion failed with committed result")

func commitGuestResult(device resultDevice, result protocol.ApplianceResult) error {
	if err := persistResult(device, result); err != nil {
		return err
	}
	if result.Outcome != "succeeded" {
		return ErrConversionFailed
	}
	return nil
}

type rawOutput interface {
	io.Writer
	io.Seeker
	io.ReaderAt
	Sync() error
}

type resultDevice interface {
	io.ReaderAt
	io.WriterAt
	Sync() error
}

func copyVerifiedArtifact(ctx context.Context, artifact io.ReadSeeker, output rawOutput, planned, capacity int64, digest string) error {
	if n, e := output.Seek(0, io.SeekEnd); e != nil || n != capacity {
		return ErrDisk
	}
	if _, e := artifact.Seek(0, io.SeekStart); e != nil {
		return e
	}
	if _, e := output.Seek(0, io.SeekStart); e != nil {
		return e
	}
	if _, e := io.CopyN(output, contextReader{ctx, artifact}, planned); e != nil {
		return e
	}
	if e := output.Sync(); e != nil {
		return e
	}
	stage("output-readback")
	return verify.Disk(contextReaderAt{ctx, output}, planned, digest)
}

func persistResult(device resultDevice, result protocol.ApplianceResult) error {
	slot, e := protocol.EncodeApplianceSlot(result)
	if e != nil {
		return ErrCommand
	}
	if n, e := device.WriteAt(slot, protocol.VMResultOffset); e != nil || n != len(slot) {
		return ErrCommand
	}
	if e := device.Sync(); e != nil {
		return ErrCommand
	}
	readback := make([]byte, len(slot))
	if n, e := device.ReadAt(readback, protocol.VMResultOffset); e != nil || n != len(slot) || !bytes.Equal(readback, slot) {
		return ErrCommand
	}
	return nil
}
