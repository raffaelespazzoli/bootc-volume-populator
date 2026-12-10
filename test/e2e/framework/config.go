// Package framework holds the cluster-independent decisions of the kind e2e
// suite so they can be unit tested without a cluster.
package framework

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"
	"time"
)

const (
	// DefaultCluster matches hack/dev-env.sh.
	DefaultCluster = "bootc-fixture-tracer"
	// SystemNamespace hosts the controller, workers, primes and trusted state.
	SystemNamespace = "bootc-fixture-system"
	// TenantNamespace hosts BootcImages and original PVCs.
	TenantNamespace = "bootc-fixture-tenant"
	// Release is the Helm release name used by the kind fixture.
	Release = "fixture"
	// StorageClass is the fixture CSI class that exercises prime/PV handoff.
	StorageClass = "bootc-fixture-csi"

	defaultWait = 240 * time.Second
	minWait     = 30 * time.Second
	maxWait     = 1800 * time.Second
)

// Config locates the administrator-prepared kind fixture.
type Config struct {
	Cluster  string
	StateDir string
	// PhaseWait bounds each wait for a PVC phase annotation.
	PhaseWait time.Duration
	// RetryWait bounds waiting for a full retry schedule to exhaust.
	RetryWait time.Duration
}

// Kubeconfig is the fixture-scoped kubeconfig written by hack/kind/setup.sh.
func (c Config) Kubeconfig() string { return filepath.Join(c.StateDir, "kubeconfig") }

// Values is the digest-pinned chart values file written by hack/kind/build-images.sh.
func (c Config) Values() string { return filepath.Join(c.StateDir, "values.json") }

// Context is the kubeconfig context kind creates for the cluster.
func (c Config) Context() string { return "kind-" + c.Cluster }

// LoadConfig mirrors hack/dev-env.sh defaults; explicit environment overrides win.
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{Cluster: getenv("BOOTC_FIXTURE_CLUSTER_NAME"), StateDir: getenv("BOOTC_FIXTURE_STATE_DIR"), PhaseWait: defaultWait, RetryWait: 900 * time.Second}
	if c.Cluster == "" {
		c.Cluster = DefaultCluster
	}
	if c.StateDir == "" {
		base := getenv("XDG_STATE_HOME")
		if base == "" {
			home := getenv("HOME")
			if home == "" {
				return Config{}, fmt.Errorf("HOME or BOOTC_FIXTURE_STATE_DIR must be set")
			}
			base = filepath.Join(home, ".local", "state")
		}
		c.StateDir = filepath.Join(base, "bootc-volume-populator", "fixture")
	}
	var err error
	if c.PhaseWait, err = seconds(getenv, "BOOTC_FIXTURE_WAIT_SECONDS", c.PhaseWait, maxWait); err != nil {
		return Config{}, err
	}
	if c.RetryWait, err = seconds(getenv, "BOOTC_RETRY_WAIT_SECONDS", c.RetryWait, 3600*time.Second); err != nil {
		return Config{}, err
	}
	return c, nil
}

func seconds(getenv func(string) string, name string, fallback, upper time.Duration) (time.Duration, error) {
	raw := getenv(name)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	d := time.Duration(n) * time.Second
	if err != nil || d < minWait || d > upper {
		return 0, fmt.Errorf("%s must be an integer in %d–%d seconds, got %q", name, int(minWait.Seconds()), int(upper.Seconds()), raw)
	}
	return d, nil
}

// NewRunID returns a fresh DNS-safe identifier that isolates one test's resources.
func NewRunID() (string, error) {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate run ID: %w", err)
	}
	return hex.EncodeToString(b), nil
}
