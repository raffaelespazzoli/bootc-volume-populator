package appliance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

var diagnosticPattern = regexp.MustCompile(`bootc-appliance (stage=(devices|scratch-layout|scratch-filesystem|credentials|source-pull|builder-pull|builder-load|planning|capacity-rejected|build-started|artifact-verify|output-write|output-readback)|elapsedSeconds=[0-9]{1,6})$`)

type diagnosticWriter struct {
	destination io.Writer
	line        []byte
	discard     bool
	emitted     int
	unfiltered  bool
}

func (w *diagnosticWriter) Write(data []byte) (int, error) {
	if w.unfiltered {
		return w.destination.Write(data)
	}
	for _, value := range data {
		if value == '\n' || value == '\r' {
			if !w.discard && w.emitted < 64 {
				if index := bytes.Index(w.line, []byte("BOOTC_APPLIANCE_MEASUREMENT ")); index >= 0 {
					raw := w.line[index+len("BOOTC_APPLIANCE_MEASUREMENT "):]
					if safeMeasurement(raw) {
						_, _ = fmt.Fprintln(w.destination, "BOOTC_APPLIANCE_MEASUREMENT "+string(raw))
						w.emitted++
					}
				} else if found := diagnosticPattern.Find(w.line); found != nil {
					_, _ = fmt.Fprintln(w.destination, string(found))
					w.emitted++
				}
			}
			w.line = w.line[:0]
			w.discard = false
		} else if !w.discard {
			if len(w.line) >= 4096 {
				w.line = w.line[:0]
				w.discard = true
			} else {
				w.line = append(w.line, value)
			}
		}
	}
	return len(data), nil
}

func safeMeasurement(raw []byte) bool {
	if protocol.ValidateJSON(raw, 2048) != nil {
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 10 {
		return false
	}
	for _, key := range []string{"schemaVersion", "sampleIntervalSeconds", "samples", "samplingErrors", "elapsedSeconds", "guestMemoryBytes", "memoryUsedPeakBytes", "scratchFilesystemBytes", "scratchUsedPeakBytes", "guestCPUNonIdleFraction"} {
		if value, ok := fields[key]; !ok || bytes.Equal(value, []byte("null")) {
			return false
		}
	}
	var m Measurement
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&m) != nil {
		return false
	}
	return m.SchemaVersion == 1 && m.SampleIntervalSeconds == 1 && m.Samples > 0 && m.Samples <= 86402 && m.ElapsedSeconds > 0 && m.ElapsedSeconds <= 86500 && m.GuestCPUNonIdleFraction >= 0 && m.GuestCPUNonIdleFraction <= 1 && m.MemoryUsedPeakBytes <= m.GuestMemoryBytes && m.ScratchUsedPeakBytes <= m.ScratchFilesystemBytes
}
