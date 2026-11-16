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

func TestGuestOutcomeStages(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"source-pull", "pulling"}, {"builder-pull", "pulling"},
		{"planning", "converting"}, {"capacity-rejected", "converting"}, {"build-started", "converting"},
		{"artifact-verify", "verifying"}, {"output-write", "verifying"}, {"SECRET arbitrary error", "converting"},
	} {
		if got := guestOutcomeStage(tc.name); got != tc.want {
			t.Fatalf("%s: %s", tc.name, got)
		}
	}
}
