package command

import "testing"

func TestValidLogLevel(t *testing.T) {
	if defaultLogLevel != "info" || !ValidLogLevel(defaultLogLevel) || !ValidLogLevel("debug") {
		t.Fatal(defaultLogLevel)
	}
	for _, level := range []string{"", "trace", "DEBUG", "Info", "warn", "verbose"} {
		if ValidLogLevel(level) {
			t.Fatal(level)
		}
	}
}
