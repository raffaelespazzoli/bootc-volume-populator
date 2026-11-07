// The fixture worker produces simulated bytes only; it never invokes a converter.
package main

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"

	"github.com/redhat-cop/bootc-volume-populator/internal/fixture"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

func main() { os.Exit(run()) }
func run() int {
	source := flag.String("source", "", "frozen digest-qualified source")
	output := flag.String("output", "/output/disk.raw", "persistent fixture output")
	scratch := flag.String("scratch", "/scratch", "separate scratch mount")
	result := flag.String("result", "/dev/termination-log", "termination result")
	verify := flag.Bool("verify-only", false, "read persisted simulated output")
	flag.Parse()
	if *verify {
		if fixture.Verify(*output) != nil {
			return 1
		}
		return 0
	}
	o := protocol.Outcome{SchemaVersion: 1, Outcome: "failed", Stage: "verifying", Category: "OutputVerificationFailed"}
	code := 1
	if strings.Contains(*source, "@sha256:") && filepath.Clean(*scratch) != filepath.Dir(filepath.Clean(*output)) {
		// Exercise the scratch mount separately without leaking source or credential data.
		if err := os.WriteFile(filepath.Join(*scratch, "simulated-workspace"), []byte("simulated\n"), 0600); err == nil {
			if err := fixture.WriteVerified(*output); err == nil {
				o.Outcome = "succeeded"
				o.Category = "Success"
				code = 0
			}
		}
	}
	data, err := json.Marshal(o)
	if err != nil {
		return 1
	}
	if err := os.WriteFile(*result, data, 0600); err != nil {
		return 1
	}
	return code
}
