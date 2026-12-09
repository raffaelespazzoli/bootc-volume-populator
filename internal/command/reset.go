package command

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/reset"
)

// RunReset executes one output reset. It does not create a Kubernetes client or token.
func RunReset(args []string) int {
	fs := flag.NewFlagSet("reset", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mode := fs.String("mode", "", "output mode")
	invocation := fs.String("invocation", "", "reset invocation")
	output := fs.String("output", "", "output path")
	if fs.Parse(args) != nil {
		return 1
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	if Reset(ctx, *mode, *output, *invocation, "/dev/termination-log") != nil {
		return 1
	}
	return 0
}

// Reset performs the closed v1 reset and publishes its result only after success.
func Reset(ctx context.Context, mode, output, invocation, resultPath string) error {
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
		if err != nil {
			_ = diag.Error(err, "output reset execution failed", "mode", mode)
		} else if ctx.Err() != nil {
			_ = diag.Error(ctx.Err(), "output reset interrupted")
		} else {
			diag.Note("output reset rejected: empty invocation")
		}
		return reset.ErrUnsafe
	}
	data, _ := json.Marshal(struct {
		Version    int    `json:"version"`
		Invocation string `json:"invocation"`
	}{1, invocation})
	if ctx.Err() != nil {
		_ = diag.Error(ctx.Err(), "output reset interrupted before result write")
		return reset.ErrUnsafe
	}
	if err = os.WriteFile(resultPath, data, 0600); err != nil {
		return diag.Error(err, "output reset result write failed", "path", resultPath)
	}
	if ctx.Err() != nil {
		_ = diag.Error(ctx.Err(), "output reset interrupted after result write")
		return reset.ErrUnsafe
	}
	return nil
}
