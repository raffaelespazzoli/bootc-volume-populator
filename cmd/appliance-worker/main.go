// appliance-worker executes the packaged conversion runtime inside its guest.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/redhat-cop/bootc-volume-populator/internal/appliance"
)

func run() int {
	configPath := flag.String("config", "/sys/firmware/qemu_fw_cfg/by_name/opt/bootc/config/raw", "Data-only guest configuration")
	flag.Parse()
	stream, e := os.Open(*configPath)
	if e != nil {
		return 1
	}
	raw, e := io.ReadAll(io.LimitReader(stream, 8193))
	_ = stream.Close()
	if e != nil {
		return 1
	}
	cfg, e := appliance.DecodeConfig(raw, true)
	if e != nil {
		return 1
	}
	executable, e := os.Executable()
	if e != nil {
		return 1
	}
	binary, e := os.Open(executable)
	if e != nil {
		return 1
	}
	hash := sha256.New()
	_, e = io.Copy(hash, binary)
	_ = binary.Close()
	if e != nil || hex.EncodeToString(hash.Sum(nil)) != cfg.RuntimeSHA256 {
		return 1
	}
	if appliance.EnableSubreaper() != nil {
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	return guestExitCode(appliance.Guest(ctx, cfg))
}

func guestExitCode(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, appliance.ErrConversionFailed) {
		return 2
	}
	return 1
}

func main() { os.Exit(run()) }
