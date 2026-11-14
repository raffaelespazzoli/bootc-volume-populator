package appliance

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestMeasurementParsingAndDiagnosticBoundary(t *testing.T) {
	total, idle, ok := cpuTicks([]byte("cpu 100 20 30 400 50 6 7 8 9 10\n"))
	if !ok || total != 621 || idle != 450 {
		t.Fatal(total, idle, ok)
	}
	memory, available, ok := memoryBytes([]byte("MemTotal: 1024 kB\nMemAvailable: 512 kB\n"))
	if !ok || memory != 1048576 || available != 524288 {
		t.Fatal(memory, available, ok)
	}
	if _, _, ok = memoryBytes([]byte("MemTotal: -1 kB\nMemAvailable: 1 kB")); ok {
		t.Fatal("negative memory")
	}
	m := Measurement{SchemaVersion: 1, SampleIntervalSeconds: 1, Samples: 2, ElapsedSeconds: 1, GuestMemoryBytes: 100, MemoryUsedPeakBytes: 50, ScratchFilesystemBytes: 200, ScratchUsedPeakBytes: 50, GuestCPUNonIdleFraction: 0.5}
	raw, _ := json.Marshal(m)
	var out bytes.Buffer
	writer := diagnosticWriter{destination: &out}
	_, _ = writer.Write(append(append([]byte("[ systemd ] BOOTC_APPLIANCE_MEASUREMENT "), raw...), '\n'))
	if !strings.Contains(out.String(), string(raw)) {
		t.Fatal("measurement missing")
	}
	for _, data := range []string{strings.Replace(string(raw), `"samples":2`, `"samples":"secret"`, 1), strings.Replace(string(raw), `"samples":2`, `"unknown":2`, 1), strings.Replace(string(raw), `"samples":2`, `"samples":2,"samples":3`, 1), strings.Replace(string(raw), `"samples":2`, `"Samples":2`, 1)} {
		if safeMeasurement([]byte(data)) {
			t.Fatal("unsafe measurement accepted")
		}
	}
}
