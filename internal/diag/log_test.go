package diag

import "testing"

func TestSetLevelGatesDebug(t *testing.T) {
	SetLevel(LevelInfo)
	if debugEnabled.Load() {
		t.Fatal("info must disable debug")
	}
	SetLevel(LevelDebug)
	if !debugEnabled.Load() {
		t.Fatal("debug must enable debug")
	}
	SetLevel("trace")
	if debugEnabled.Load() {
		t.Fatal("unknown levels must not enable debug")
	}
	SetLevel(LevelInfo)
}
