// Package reset implements the output-only reset-v1 protocol.
package reset

import (
	"context"
	"errors"
	"io"
	"os"
	"syscall"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
)

// ErrUnsafe is deliberately bounded and never includes a filesystem entry or secret.
var ErrUnsafe = errors.New("unsafe output reset")

func unsafeReset(detail string) error {
	diag.Note("output reset rejected", "detail", detail)
	return ErrUnsafe
}

// Filesystem removes only the two canonical partial output files. It validates the
// complete directory before changing it, follows no symlinks, and syncs removals.
func Filesystem(ctx context.Context, path string) error {
	if ctx.Err() != nil {
		return unsafeReset("precondition")
	}
	fd, e := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if e != nil {
		return unsafeReset("precondition")
	}
	dir := os.NewFile(uintptr(fd), "output")
	defer dir.Close()
	entries, e := dir.ReadDir(-1)
	if e != nil {
		return unsafeReset("precondition")
	}
	type retained struct {
		name string
		file *os.File
		stat syscall.Stat_t
	}
	files := []retained{}
	defer func() {
		for _, f := range files {
			_ = f.file.Close()
		}
	}()
	for _, entry := range entries {
		if ctx.Err() != nil {
			return unsafeReset("precondition")
		}
		if entry.Name() != "disk.img" && entry.Name() != "disk.raw" {
			return unsafeReset("precondition")
		}
		child, e := syscall.Openat(fd, entry.Name(), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if e != nil {
			return unsafeReset("precondition")
		}
		f := os.NewFile(uintptr(child), "partial-output")
		var stat syscall.Stat_t
		if syscall.Fstat(child, &stat) != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Nlink != 1 {
			_ = f.Close()
			return unsafeReset("precondition")
		}
		files = append(files, retained{entry.Name(), f, stat})
	}
	for _, f := range files {
		if ctx.Err() != nil {
			return unsafeReset("precondition")
		}
		// Reopen relative to the retained directory and compare inode identity before unlink.
		child, e := syscall.Openat(fd, f.name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if e != nil {
			return unsafeReset("precondition")
		}
		var stat syscall.Stat_t
		e = syscall.Fstat(child, &stat)
		_ = syscall.Close(child)
		if e != nil || stat.Dev != f.stat.Dev || stat.Ino != f.stat.Ino || stat.Nlink != 1 || stat.Mode&syscall.S_IFMT != syscall.S_IFREG {
			return unsafeReset("precondition")
		}
		if ctx.Err() != nil || syscall.Unlinkat(fd, f.name) != nil {
			return unsafeReset("precondition")
		}
	}
	if ctx.Err() != nil || dir.Sync() != nil || ctx.Err() != nil {
		return unsafeReset("precondition")
	}
	return nil
}

// Block clears all usable bytes, including the tail beyond a smaller new artifact.
func Block(ctx context.Context, path string) error {
	fd, e := syscall.Open(path, syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if e != nil {
		return unsafeReset("precondition")
	}
	f := os.NewFile(uintptr(fd), "output")
	defer f.Close()
	info, e := f.Stat()
	if e != nil || info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
		return unsafeReset("precondition")
	}
	return clear(ctx, f)
}

func clear(ctx context.Context, f *os.File) error {
	size, e := f.Seek(0, io.SeekEnd)
	if e != nil || size <= 0 || size%512 != 0 {
		return unsafeReset("precondition")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return unsafeReset("precondition")
	}
	zeros := make([]byte, 4*1024*1024)
	for remaining := size; remaining > 0; {
		if ctx.Err() != nil {
			return unsafeReset("precondition")
		}
		n := min(int64(len(zeros)), remaining)
		written, e := f.Write(zeros[:n])
		if e != nil || int64(written) != n {
			return unsafeReset("precondition")
		}
		remaining -= n
	}
	if ctx.Err() != nil || f.Sync() != nil || ctx.Err() != nil {
		return unsafeReset("precondition")
	}
	return nil
}
