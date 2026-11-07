package protocol

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOutcomeContract(t *testing.T) {
	success := `{"schemaVersion":1,"outcome":"succeeded","stage":"verifying","category":"Success"}`
	if !Successful([]byte(success), 0) {
		t.Fatal("valid success rejected")
	}
	if Successful([]byte(success), 1) {
		t.Fatal("nonzero exit authorized completion")
	}
	for _, message := range []string{"", `{`, success + `{}`, strings.Replace(success, `"schemaVersion":1`, `"schemaVersion":2`, 1), strings.Replace(success, `"verifying"`, `"converting"`, 1), strings.Replace(success, `"Success"`, `"Unknown"`, 1), strings.Replace(success, `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), success[:len(success)-1] + `,"extra":{"a":1,"a":2}}`, strings.Repeat(" ", MaxOutcomeBytes) + success} {
		if _, err := Decode([]byte(message)); err == nil {
			t.Errorf("accepted invalid message: %.100s", message)
		}
	}
	for _, category := range []string{"CredentialRejected", "RegistryUnavailable", "UnsupportedConfiguration", "InsufficientCapacity", "StorageUnavailable", "ConversionFailed", "OutputVerificationFailed", "InternalError"} {
		message := `{"schemaVersion":1,"outcome":"failed","stage":"converting","category":"` + category + `"}`
		if _, err := Decode([]byte(message)); err != nil {
			t.Errorf("rejected %s", category)
		}
		if Successful([]byte(message), 0) {
			t.Errorf("failure %s authorized completion", category)
		}
	}
	if _, err := Decode([]byte(success[:len(success)-1] + `,"future":{"x":[1,2]}}`)); err != nil {
		t.Fatal("unknown optional field rejected")
	}
}

func TestSharedGoldenOutcomes(t *testing.T) {
	paths, err := filepath.Glob("../../testdata/protocol/*.json")
	if err != nil || len(paths) < 15 {
		t.Fatalf("missing golden fixtures: %v", err)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Decode(data)
			invalid := strings.Contains(path, ".invalid.")
			if (err != nil) != invalid {
				t.Fatalf("invalid=%t decode=%v", invalid, err)
			}
			wantSuccess := filepath.Base(path) == "success.json"
			if Successful(data, 0) != wantSuccess {
				t.Fatal("wrong golden completion decision")
			}
			if Successful(data, 1) {
				t.Fatal("nonzero exit authorized golden completion")
			}
		})
	}
}
