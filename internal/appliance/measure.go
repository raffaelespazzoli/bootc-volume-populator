//go:build linux

package appliance

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Measurement contains numeric diagnostics only and never authorizes completion.
type Measurement struct {
	SchemaVersion           int     `json:"schemaVersion"`
	SampleIntervalSeconds   int     `json:"sampleIntervalSeconds"`
	Samples                 int     `json:"samples"`
	SamplingErrors          bool    `json:"samplingErrors"`
	ElapsedSeconds          float64 `json:"elapsedSeconds"`
	GuestMemoryBytes        uint64  `json:"guestMemoryBytes"`
	MemoryUsedPeakBytes     uint64  `json:"memoryUsedPeakBytes"`
	ScratchFilesystemBytes  uint64  `json:"scratchFilesystemBytes"`
	ScratchUsedPeakBytes    uint64  `json:"scratchUsedPeakBytes"`
	GuestCPUNonIdleFraction float64 `json:"guestCPUNonIdleFraction"`
}

func cpuTicks(data []byte) (total, idle uint64, ok bool) {
	fields := strings.Fields(strings.SplitN(string(data), "\n", 2)[0])
	if len(fields) < 6 || fields[0] != "cpu" {
		return 0, 0, false
	}
	// guest and guest_nice are already included in user/nice, so exclude them.
	for i, s := range fields[1:min(len(fields), 9)] {
		v, e := strconv.ParseUint(s, 10, 64)
		if e != nil {
			return 0, 0, false
		}
		total += v
		if i == 3 || i == 4 {
			idle += v
		}
	}
	return total, idle, total >= idle
}

func memoryBytes(data []byte) (total, available uint64, ok bool) {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "kB" {
			continue
		}
		if fields[0] != "MemTotal:" && fields[0] != "MemAvailable:" {
			continue
		}
		value, e := strconv.ParseUint(fields[1], 10, 54)
		if e != nil {
			return 0, 0, false
		}
		if fields[0] == "MemTotal:" {
			total = value * 1024
		} else {
			available = value * 1024
		}
	}
	return total, available, total > 0 && available > 0 && available <= total
}

func startMeasurements(path string, started time.Time) func() {
	stop := make(chan struct{})
	done := make(chan Measurement, 1)
	go func() {
		m := Measurement{SchemaVersion: 1, SampleIntervalSeconds: 1}
		var firstTotal, firstIdle, lastTotal, lastIdle uint64
		sample := func() {
			memory, e := os.ReadFile("/proc/meminfo")
			total, available, ok := memoryBytes(memory)
			if e != nil || !ok {
				m.SamplingErrors = true
			} else {
				m.GuestMemoryBytes = total
				m.MemoryUsedPeakBytes = max(m.MemoryUsedPeakBytes, total-available)
			}
			var fs syscall.Statfs_t
			if syscall.Statfs(path, &fs) != nil || fs.Bsize <= 0 || fs.Blocks < fs.Bfree {
				m.SamplingErrors = true
			} else {
				m.ScratchFilesystemBytes = fs.Blocks * uint64(fs.Bsize)
				m.ScratchUsedPeakBytes = max(m.ScratchUsedPeakBytes, (fs.Blocks-fs.Bfree)*uint64(fs.Bsize))
			}
			cpu, e := os.ReadFile("/proc/stat")
			ct, ci, ok := cpuTicks(cpu)
			if e != nil || !ok {
				m.SamplingErrors = true
			} else {
				if m.Samples == 0 {
					firstTotal = ct
					firstIdle = ci
				}
				lastTotal = ct
				lastIdle = ci
			}
			m.Samples++
		}
		sample()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				sample()
			case <-stop:
				sample()
				m.ElapsedSeconds = time.Since(started).Seconds()
				if lastTotal > firstTotal && lastIdle >= firstIdle && lastIdle-firstIdle <= lastTotal-firstTotal {
					m.GuestCPUNonIdleFraction = 1 - float64(lastIdle-firstIdle)/float64(lastTotal-firstTotal)
				} else {
					m.SamplingErrors = true
				}
				done <- m
				return
			}
		}
	}()
	return func() {
		close(stop)
		m := <-done
		data, _ := json.Marshal(m)
		fmt.Println("BOOTC_APPLIANCE_MEASUREMENT " + string(data))
	}
}
