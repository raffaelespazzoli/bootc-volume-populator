package appliance

import (
	"fmt"
	"testing"
)

func TestPlannedBytes(t *testing.T) {
	manifest := func(size string) string {
		return fmt.Sprintf(`{"version":"2","pipelines":[{"name":"image","stages":[{"type":"org.osbuild.truncate","options":{"filename":"disk.raw","size":%s}}]}]}`, size)
	}
	for _, n := range []int64{1048576, 10 * 1024 * 1024 * 1024, 32 * 1024 * 1024 * 1024} {
		got, e := PlannedBytes([]byte(manifest(fmt.Sprintf(`"%d"`, n))))
		if e != nil || got != n {
			t.Fatalf("size %d: %d %v", n, got, e)
		}
	}
	for _, raw := range []string{`"1048577"`, `"0"`, `"-512"`, `"9223372036854775808"`, `1048576`, `true`, `"01048576"`, `null`} {
		if _, e := PlannedBytes([]byte(manifest(raw))); e == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	for _, raw := range []string{`{}`, `{"version":"2","version":"2","pipelines":[]}`, `{"version":"2","pipelines":[{"name":"image","stages":[]}]}`} {
		if _, e := PlannedBytes([]byte(raw)); e == nil {
			t.Fatal("accepted missing/duplicate plan")
		}
	}
}
