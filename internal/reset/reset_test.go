package reset

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFilesystemRemovesCanonicalOutputOnly(t *testing.T) {
	for _, kind := range []string{"file", "symlink", "hardlink", "directory", "unexpected"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			name := filepath.Join(dir, "disk.img")
			outside := filepath.Join(t.TempDir(), "keep")
			_ = os.WriteFile(outside, []byte("keep"), 0600)
			switch kind {
			case "file":
				_ = os.WriteFile(name, []byte("partial"), 0600)
			case "symlink":
				_ = os.Symlink(outside, name)
			case "hardlink":
				_ = os.Link(outside, name)
			case "directory":
				_ = os.Mkdir(name, 0700)
			case "unexpected":
				_ = os.WriteFile(filepath.Join(dir, "surprise"), []byte("keep"), 0600)
			}
			err := Filesystem(context.Background(), dir)
			if kind == "file" {
				if err != nil {
					t.Fatal(err)
				}
				if _, err = os.Lstat(name); !os.IsNotExist(err) {
					t.Fatal("partial remains")
				}
			} else if err == nil {
				t.Fatal("unsafe reset allowed")
			}
			data, _ := os.ReadFile(outside)
			if string(data) != "keep" {
				t.Fatal("outside output changed")
			}
		})
	}
}
func TestClearRemovesTailAndCancellationFails(t *testing.T) {
	f, e := os.CreateTemp(t.TempDir(), "device-model")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	original := bytes.Repeat([]byte{0xff}, 8<<20)
	if _, e = f.Write(original); e != nil {
		t.Fatal(e)
	}
	if e = clear(context.Background(), f); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(f.Name())
	if e != nil || len(data) != len(original) || !bytes.Equal(data, make([]byte, len(original))) {
		t.Fatal("stale tail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if clear(ctx, f) == nil {
		t.Fatal("interruption accepted")
	}
	if Block(context.Background(), f.Name()) == nil {
		t.Fatal("regular file accepted as Block")
	}
}

func TestFilesystemCancelledBeforeMutation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "disk.img")
	if e := os.WriteFile(path, []byte("partial"), 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if Filesystem(ctx, dir) == nil {
		t.Fatal("cancelled reset succeeded")
	}
	if _, e := os.Stat(path); e != nil {
		t.Fatal("cancelled reset removed output")
	}
}

type cancelAfterRemoval struct {
	context.Context
	path   string
	cancel context.CancelFunc
}

func (c cancelAfterRemoval) Err() error {
	if _, e := os.Lstat(c.path); os.IsNotExist(e) {
		c.cancel()
	}
	return c.Context.Err()
}
func TestFilesystemCancellationAfterMutationCannotSucceed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "disk.img")
	if e := os.WriteFile(path, []byte("partial"), 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if Filesystem(cancelAfterRemoval{ctx, path, cancel}, dir) == nil {
		t.Fatal("reset reported success after cancellation")
	}
}
