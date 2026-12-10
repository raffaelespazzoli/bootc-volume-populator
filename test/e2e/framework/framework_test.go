package framework

import (
	"regexp"
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func TestLoadConfigDefaults(t *testing.T) {
	c, err := LoadConfig(env(map[string]string{"HOME": "/home/u"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Cluster != DefaultCluster || c.StateDir != "/home/u/.local/state/bootc-volume-populator/fixture" || c.PhaseWait != 240*time.Second {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.Context() != "kind-bootc-fixture-tracer" || c.Kubeconfig() != c.StateDir+"/kubeconfig" || c.Values() != c.StateDir+"/values.json" {
		t.Fatalf("unexpected derived paths: %+v", c)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	c, err := LoadConfig(env(map[string]string{
		"XDG_STATE_HOME":             "/state",
		"BOOTC_FIXTURE_CLUSTER_NAME": "other",
		"BOOTC_FIXTURE_WAIT_SECONDS": "900",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Cluster != "other" || c.StateDir != "/state/bootc-volume-populator/fixture" || c.PhaseWait != 900*time.Second {
		t.Fatalf("overrides ignored: %+v", c)
	}
	c, err = LoadConfig(env(map[string]string{"BOOTC_FIXTURE_STATE_DIR": "/explicit"}))
	if err != nil || c.StateDir != "/explicit" {
		t.Fatalf("explicit state dir: %+v %v", c, err)
	}
}

func TestLoadConfigRejectsInvalidWait(t *testing.T) {
	for _, raw := range []string{"29", "1801", "soon", "-5"} {
		if _, err := LoadConfig(env(map[string]string{"HOME": "/h", "BOOTC_FIXTURE_WAIT_SECONDS": raw})); err == nil {
			t.Errorf("wait %q accepted", raw)
		}
	}
	if _, err := LoadConfig(env(map[string]string{})); err == nil {
		t.Error("missing HOME and state dir accepted")
	}
}

func TestNewRunIDIsDNSSafeAndFresh(t *testing.T) {
	a, err := NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewRunID()
	if !regexp.MustCompile(`^[a-f0-9]{10}$`).MatchString(a) || a == b {
		t.Fatalf("run IDs %q %q", a, b)
	}
}

func TestPhaseReached(t *testing.T) {
	for _, tc := range []struct {
		actual, expected string
		done, err        bool
	}{
		{"succeeded", "succeeded", true, false},
		{"pending", "succeeded", false, false},
		{"", "succeeded", false, false},
		{"failed", "succeeded", false, true},
		{"failed", "failed", true, false},
		{"succeeded", "failed", false, false},
	} {
		done, err := PhaseReached(map[string]string{PhaseAnnotation: tc.actual}, tc.expected)
		if done != tc.done || (err != nil) != tc.err {
			t.Errorf("actual=%q expected=%q: done=%v err=%v", tc.actual, tc.expected, done, err)
		}
	}
}
