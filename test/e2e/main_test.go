//go:build e2e

// Package e2e is the kind integration suite. It runs the real controller with
// the simulated fixture worker; it never proves a real bootc conversion.
package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

var env *Env

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	cfg, err := framework.LoadConfig(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e config:", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	e, err := NewEnv(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e environment:", err)
		return 1
	}
	if err := e.Deploy(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "e2e deploy:", err)
		return 1
	}
	env = e
	return m.Run()
}
