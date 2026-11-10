package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenBlockRejectsFilesAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("not a device"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, link, filepath.Join(dir, "missing")} {
		if f, err := openBlock(path); err == nil {
			f.Close()
			t.Fatalf("accepted non-block path %s", path)
		}
	}
}
