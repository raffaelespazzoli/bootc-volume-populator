package appliance

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

// ErrDisk means the supplied inventory cannot prove one fresh whole guest disk.
var ErrDisk = errors.New("InvalidDiskIdentity")
var guestDevice = regexp.MustCompile(`^/dev/vd[a-z]+$`)

type inventoryDisk struct {
	Path        string          `json:"path"`
	Type        string          `json:"type"`
	Size        json.Number     `json:"size"`
	Serial      string          `json:"serial"`
	ReadOnly    bool            `json:"ro"`
	Mountpoints []any           `json:"mountpoints"`
	FSType      *string         `json:"fstype"`
	Children    []inventoryDisk `json:"children"`
}

func (d *inventoryDisk) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields) < 7 || len(fields) > 8 {
		return ErrDisk
	}
	for _, key := range []string{"path", "type", "size", "serial", "ro", "mountpoints", "fstype"} {
		raw, ok := fields[key]
		if !ok || (key != "serial" && key != "fstype" && key != "mountpoints" && bytes.Equal(raw, []byte("null"))) {
			return ErrDisk
		}
	}
	if len(fields) == 8 {
		if _, ok := fields["children"]; !ok {
			return ErrDisk
		}
	}
	type plain inventoryDisk
	return json.Unmarshal(data, (*plain)(d))
}

// SelectDisk resolves a unique serial to a fresh unmounted whole virtio disk.
// Larger backing PVs are permitted; requested capacity is a lower bound.
func SelectDisk(data []byte, serial string, minimum int64) (string, int64, error) {
	if minimum < 0 || minimum%512 != 0 || serial == "" || protocol.ValidateJSON(data, 65536) != nil {
		return "", 0, ErrDisk
	}
	var inventory struct {
		Disks []inventoryDisk `json:"blockdevices"`
	}
	if json.Unmarshal(data, &inventory) != nil {
		return "", 0, ErrDisk
	}
	var matches []inventoryDisk
	var walk func([]inventoryDisk)
	walk = func(disks []inventoryDisk) {
		for _, disk := range disks {
			if disk.Serial == serial {
				matches = append(matches, disk)
			}
			walk(disk.Children)
		}
	}
	walk(inventory.Disks)
	if len(matches) != 1 {
		return "", 0, ErrDisk
	}
	disk := matches[0]
	size, e := strconv.ParseInt(string(disk.Size), 10, 64)
	if e != nil || size <= 0 || size%512 != 0 || size < minimum || disk.Type != "disk" || disk.ReadOnly || len(disk.Children) != 0 || disk.FSType != nil && *disk.FSType != "" || !guestDevice.MatchString(disk.Path) {
		return "", 0, ErrDisk
	}
	for _, m := range disk.Mountpoints {
		if m != nil && m != "" {
			return "", 0, ErrDisk
		}
	}
	return disk.Path, size, nil
}
