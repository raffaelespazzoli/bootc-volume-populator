package command

import "testing"

func TestDispatchIsolatesRoles(t *testing.T) {
	role, rest := Dispatch([]string{"controller", "--namespace=system"})
	if role != "controller" || len(rest) != 1 || rest[0] != "--namespace=system" {
		t.Fatalf("controller dispatch: %s %v", role, rest)
	}
	role, rest = Dispatch([]string{"--mode", "Block", "--invocation", "id", "--output", "/output"})
	if role != "reset" || rest[0] != "--mode" {
		t.Fatalf("legacy reset: %s %v", role, rest)
	}
	role, _ = Dispatch([]string{"reset", "--mode=Filesystem"})
	if role != "reset" {
		t.Fatal(role)
	}
	role, rest = Dispatch([]string{"--scratch", "/dev/scratch", "--expectation", "{}"})
	if role != "verify" || rest[0] != "--scratch" {
		t.Fatalf("legacy verify: %s %v", role, rest)
	}
	role, _ = Dispatch([]string{"--worker-mode=fixture", "--namespace=system"})
	if role != "controller" {
		t.Fatalf("legacy controller: %s", role)
	}
	if role, _ := Dispatch([]string{"helper"}); role != "" {
		t.Fatal("unknown role accepted")
	}
}
