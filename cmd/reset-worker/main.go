package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/redhat-cop/bootc-volume-populator/internal/reset"
)

func main() {
	mode := flag.String("mode", "", "output mode")
	invocation := flag.String("invocation", "", "reset invocation")
	output := flag.String("output", "", "output path")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	if run(ctx, *mode, *output, *invocation, "/dev/termination-log") != nil {
		os.Exit(1)
	}
}

func run(ctx context.Context, mode, output, invocation, resultPath string) error {
	var err error
	switch mode {
	case "Block":
		err = reset.Block(ctx, output)
	case "Filesystem":
		err = reset.Filesystem(ctx, output)
	default:
		err = reset.ErrUnsafe
	}
	if err != nil || ctx.Err() != nil || invocation == "" {
		return reset.ErrUnsafe
	}
	data, _ := json.Marshal(struct {
		Version    int    `json:"version"`
		Invocation string `json:"invocation"`
	}{1, invocation})
	if ctx.Err() != nil {
		return reset.ErrUnsafe
	}
	if err = os.WriteFile(resultPath, data, 0600); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return reset.ErrUnsafe
	}
	return nil
}
