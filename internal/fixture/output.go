// Package fixture writes explicitly simulated deterministic disk bytes for the kind tracer.
package fixture

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
)

// Bytes is deliberately not a bootable disk or an OCI image conversion.
func Bytes() []byte {
	return bytes.Repeat([]byte("SIMULATED BOOTC VOLUME POPULATOR FIXTURE v1\n"), 256)
}

// WriteVerified exclusively creates output, syncs and closes it, then independently reopens it.
// Existing output is never overwritten, including after an interrupted invocation.
func WriteVerified(path string) error {
	expected := Bytes()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return diag.Error(err, "fixture output create failed", "path", path)
	}
	_, writeErr := f.Write(expected)
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return diag.Error(err, "fixture output write failed", "path", path)
	}
	return Verify(path)
}

// Verify checks the complete persisted length and SHA-256, including trailing bytes.
func Verify(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return diag.Error(err, "fixture output create failed", "path", path)
	}
	hash := sha256.New()
	n, readErr := io.Copy(hash, f)
	closeErr := f.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return diag.Error(err, "fixture output verify read failed", "path", path)
	}
	expected := Bytes()
	digest := sha256.Sum256(expected)
	if n != int64(len(expected)) || !bytes.Equal(hash.Sum(nil), digest[:]) {
		diag.Note("fixture output digest mismatch", "path", path)
		return errors.New("OutputVerificationFailed")
	}
	return nil
}
