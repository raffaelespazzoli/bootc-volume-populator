package command

import (
	"testing"
	"time"
)

func TestPopulationLimiterCapsBackoff(t *testing.T) {
	limiter := PopulationLimiter("converter")
	if limiter == nil {
		t.Fatal("expected non-nil limiter")
	}
	var delay time.Duration
	for i := 0; i < 40; i++ {
		delay = limiter.When("pvc-key")
		if delay > populationLimiterMaxDelay {
			t.Fatalf("delay %v exceeds max %v after %d requeues", delay, populationLimiterMaxDelay, i+1)
		}
	}
	if delay != populationLimiterMaxDelay {
		t.Fatalf("expected capped delay %v, got %v", populationLimiterMaxDelay, delay)
	}
	limiter.Forget("pvc-key")
	if got := limiter.When("pvc-key"); got > 5*time.Second {
		t.Fatalf("after Forget expected short delay, got %v", got)
	}
}
