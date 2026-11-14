// appliance-launcher runs the isolated guest without Kubernetes API access.
package main

import (
	"context"
	"flag"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/redhat-cop/bootc-volume-populator/internal/appliance"
)

func run() int {
	path := flag.String("config", "/config/request.json", "Immutable data-only request")
	flag.Parse()
	f, e := os.Open(*path)
	if e != nil {
		return 1
	}
	raw, e := io.ReadAll(io.LimitReader(f, 8193))
	_ = f.Close()
	if e != nil {
		return 1
	}
	cfg, e := appliance.DecodeConfig(raw, false)
	if e != nil || cfg.WorkerUID != "" {
		return 1
	}
	cfg.WorkerUID = os.Getenv("POD_UID")
	if appliance.EnableSubreaper() != nil {
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if appliance.Launch(ctx, cfg) != nil {
		return 1
	}
	return 0
}

func main() { os.Exit(run()) }
