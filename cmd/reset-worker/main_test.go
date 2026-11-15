package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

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
func TestCancelledFilesystemRunDoesNotPublishSuccess(t *testing.T) {
	for _, during := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "disk.img")
		if e := os.WriteFile(path, []byte("partial"), 0600); e != nil {
			t.Fatal(e)
		}
		result := filepath.Join(t.TempDir(), "result")
		ctx, cancel := context.WithCancel(context.Background())
		var runContext context.Context = ctx
		if during {
			runContext = cancelAfterRemoval{ctx, path, cancel}
		} else {
			cancel()
		}
		err := run(runContext, "Filesystem", dir, "invocation", result)
		cancel()
		if err == nil {
			t.Fatal("cancelled run succeeded")
		}
		if _, e := os.Stat(result); !os.IsNotExist(e) {
			t.Fatal("cancelled run published result")
		}
	}
}
