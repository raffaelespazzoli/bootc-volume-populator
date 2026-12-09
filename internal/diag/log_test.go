package diag

import "testing"

func TestSetLevelGatesDebug(t *testing.T) {
	SetLevel(LevelInfo)
	if DebugEnabled() {
		t.Fatal("info must disable debug")
	}
	SetLevel(LevelDebug)
	if !DebugEnabled() {
		t.Fatal("debug must enable debug")
	}
	SetLevel("trace")
	if DebugEnabled() {
		t.Fatal("unknown levels must not enable debug")
	}
	SetLevel(LevelInfo)
}
