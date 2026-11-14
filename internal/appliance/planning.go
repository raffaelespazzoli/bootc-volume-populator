package appliance

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

// ErrPlan is a bounded failure without manifest or source-image diagnostics.
var ErrPlan = errors.New("UnsupportedConfiguration")
var decimalSize = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

// PlannedBytes accepts only one image pipeline truncate stage for disk.raw.
// The pinned builder's manifest and build must use identical customization.
func PlannedBytes(data []byte) (int64, error) {
	if protocol.ValidateJSON(data, 2*1024*1024) != nil {
		return 0, ErrPlan
	}
	// Maps deliberately preserve exact key casing instead of encoding/json's
	// case-insensitive struct-field matching.
	var manifest map[string]json.RawMessage
	if json.Unmarshal(data, &manifest) != nil {
		return 0, ErrPlan
	}
	var version string
	var pipelines []map[string]json.RawMessage
	if json.Unmarshal(manifest["version"], &version) != nil || version != "2" || json.Unmarshal(manifest["pipelines"], &pipelines) != nil {
		return 0, ErrPlan
	}
	var size int64
	count := 0
	for _, p := range pipelines {
		var name string
		var stages []map[string]json.RawMessage
		if raw := p["name"]; len(raw) != 0 {
			_ = json.Unmarshal(raw, &name)
		}
		if raw := p["stages"]; len(raw) != 0 && json.Unmarshal(raw, &stages) != nil {
			return 0, ErrPlan
		}
		for _, s := range stages {
			var kind string
			if len(s["type"]) == 0 {
				continue
			}
			if json.Unmarshal(s["type"], &kind) != nil {
				return 0, ErrPlan
			}
			if kind != "org.osbuild.truncate" {
				continue
			}
			count++
			var options map[string]json.RawMessage
			var filename, raw string
			if name != "image" || json.Unmarshal(s["options"], &options) != nil || len(options) != 2 || json.Unmarshal(options["filename"], &filename) != nil || filename != "disk.raw" || json.Unmarshal(options["size"], &raw) != nil || !decimalSize.MatchString(raw) {
				return 0, ErrPlan
			}
			n, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || n < 1048576 || n%512 != 0 {
				return 0, ErrPlan
			}
			size = n
		}
	}
	if count != 1 {
		return 0, ErrPlan
	}
	return size, nil
}
