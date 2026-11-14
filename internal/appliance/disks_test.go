package appliance

import (
	"encoding/json"
	"testing"
)

func TestSelectDisk(t *testing.T) {
	fresh := func() map[string]any {
		return map[string]any{"path": "/dev/vdb", "type": "disk", "size": int64(40 * 1024 * 1024 * 1024), "serial": "scratch-12345678", "ro": false, "mountpoints": []any{nil}, "fstype": nil}
	}
	encode := func(disks ...map[string]any) []byte {
		b, e := json.Marshal(map[string]any{"blockdevices": disks})
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	data := encode(fresh())
	if path, size, e := SelectDisk(data, "scratch-12345678", 20*1024*1024*1024); e != nil || path != "/dev/vdb" || size != 40*1024*1024*1024 {
		t.Fatal(path, size, e)
	}
	if _, _, e := SelectDisk(data, "scratch-12345678", 41*1024*1024*1024); e == nil {
		t.Fatal("undersized disk")
	}
	if _, _, e := SelectDisk(encode(fresh(), fresh()), "scratch-12345678", 0); e == nil {
		t.Fatal("duplicate serial")
	}
	for field, value := range map[string]any{"path": "/dev/sda", "type": "part", "size": 513, "ro": true, "mountpoints": []any{"/mounted"}, "fstype": "xfs", "children": []any{fresh()}} {
		disk := fresh()
		disk[field] = value
		if _, _, e := SelectDisk(encode(disk), "scratch-12345678", 0); e == nil {
			t.Fatal("accepted " + field)
		}
	}
}
