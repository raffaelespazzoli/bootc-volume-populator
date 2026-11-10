package main

import (
	"strings"
	"testing"
	"time"
)

func TestVMImagePinsRejectUnsupportedRegistryBeforeReconciliation(t *testing.T) {
	valid := "quay.io/example/worker@sha256:" + strings.Repeat("a", 64)
	if !vmImagePinsValid(valid, valid, valid) {
		t.Fatal("accepted Quay pins rejected")
	}
	for _, invalid := range []string{
		"docker.io/example/worker@sha256:" + strings.Repeat("a", 64),
		"quay.io/example/worker:latest", "", "quay.io/example/worker@sha256:" + strings.Repeat("A", 64),
		"quay.io/example/worker @sha256:" + strings.Repeat("a", 64),
	} {
		for index := 0; index < 3; index++ {
			pins := []string{valid, valid, valid}
			pins[index] = invalid
			if vmImagePinsValid(pins...) {
				t.Fatalf("accepted unsupported pin at position %d: %q", index, invalid)
			}
		}
	}
}

func TestVMReconciliationPollIsBoundedWithoutChangingFixtureQueue(t *testing.T) {
	if populationLimiter("fixture") != nil {
		t.Fatal("fixture must retain the library default queue")
	}
	limiter := populationLimiter("vm")
	for n := 0; n < 30; n++ {
		delay := limiter.When("pvc/test/request")
		if delay < time.Second || delay > 30*time.Second || n > 5 && delay != 30*time.Second {
			t.Fatalf("poll %d delay %s", n, delay)
		}
	}
	if delay := limiter.When("pvc/test/other"); delay != time.Second {
		t.Fatalf("unrelated request inherited delay: %s", delay)
	}
	limiter.Forget("pvc/test/request")
	if delay := limiter.When("pvc/test/request"); delay != time.Second {
		t.Fatalf("completed reconciliation retained backoff: %s", delay)
	}
}
