package fixture

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPersistentOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "disk.raw")
	if err := WriteVerified(path); err != nil {
		t.Fatal(err)
	}
	if err := Verify(path); err != nil {
		t.Fatal(err)
	}
	if err := WriteVerified(path); err == nil {
		t.Fatal("existing output overwritten")
	}
	if err := os.WriteFile(path, append(Bytes(), 0), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(path); err == nil {
		t.Fatal("trailing corruption accepted")
	}
	if err := os.WriteFile(path, Bytes()[:20], 0600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(path); err == nil {
		t.Fatal("truncation accepted")
	}
}
