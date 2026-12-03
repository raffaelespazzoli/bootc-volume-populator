package appliance

import (
	"bytes"
	"strings"
	"testing"
)

func TestDiagnosticsBoundedAndFiltered(t *testing.T) {
	var result bytes.Buffer
	writer := &diagnosticWriter{destination: &result}
	for _, part := range []string{"secret from kernel\nbootc-appliance stage=plan", "ning\r\n", strings.Repeat("x", 5000) + "bootc-appliance stage=devices\n", "bootc-appliance stage=credentials secret\n", "bootc-appliance elapsedSeconds=42\n"} {
		if n, e := writer.Write([]byte(part)); e != nil || n != len(part) {
			t.Fatal(n, e)
		}
	}
	if result.String() != "bootc-appliance stage=planning\nbootc-appliance elapsedSeconds=42\n" {
		t.Fatalf("unexpected diagnostics: %q", result.String())
	}
}

func TestDiagnosticsInfoEmitsBuilderLoadAndDropsBuilderText(t *testing.T) {
	var result bytes.Buffer
	writer := &diagnosticWriter{destination: &result}
	input := "image-builder: Error: registry.example/secret-token\nbootc-appliance stage=builder-load\nbootc-appliance stage=planning\nnot-a-stage\n"
	if n, e := writer.Write([]byte(input)); e != nil || n != len(input) {
		t.Fatal(n, e)
	}
	if result.String() != "bootc-appliance stage=builder-load\nbootc-appliance stage=planning\n" {
		t.Fatalf("unexpected diagnostics: %q", result.String())
	}
	if strings.Contains(result.String(), "secret-token") || strings.Contains(result.String(), "image-builder") {
		t.Fatalf("default log included builder text: %q", result.String())
	}
}

func TestDiagnosticsDebugPassesBuilderText(t *testing.T) {
	var result bytes.Buffer
	writer := &diagnosticWriter{destination: &result, unfiltered: true}
	line := "image-builder: planner failed registry.example/secret-token\n"
	input := "bootc-appliance stage=builder-load\n" + strings.Repeat(line, 70) + strings.Repeat("x", 5000) + "\n"
	if n, e := writer.Write([]byte(input)); e != nil || n != len(input) {
		t.Fatal(n, e)
	}
	if result.String() != input {
		t.Fatalf("debug log filtered: got %d want %d", result.Len(), len(input))
	}
}

func TestGuestOutcomeStages(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"source-pull", "pulling"}, {"builder-pull", "pulling"}, {"builder-load", "pulling"},
		{"planning", "converting"}, {"capacity-rejected", "converting"}, {"build-started", "converting"},
		{"artifact-verify", "verifying"}, {"output-write", "verifying"}, {"SECRET arbitrary error", "converting"},
	} {
		if got := guestOutcomeStage(tc.name); got != tc.want {
			t.Fatalf("%s: %s", tc.name, got)
		}
	}
}
