//go:build linux

// Package appliance implements the packaged guest and direct-QEMU runtime.
package appliance

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// ErrCommand deliberately excludes command arguments and subprocess diagnostics.
var ErrCommand = errors.New("CommandFailed")

// EnableSubreaper makes the launcher reap orphaned helpers before it exits.
// It must be called once by the executable before starting subprocesses.
func EnableSubreaper() error {
	_, _, errno := syscall.Syscall6(syscall.SYS_PRCTL, 36, 1, 0, 0, 0, 0)
	if errno != 0 {
		return ErrCommand
	}
	return nil
}

type boundedOutput struct {
	buffer bytes.Buffer
	limit  int
	abort  func()
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buffer.Len() {
		if b.abort != nil {
			b.abort()
		}
		return 0, ErrCommand
	}
	return b.buffer.Write(p)
}

// Run executes one process group without exposing stderr or command arguments.
// It kills the entire group on cancellation, output overflow, and leader exit,
// then reaps adopted group members. Call EnableSubreaper in the executable.
func Run(ctx context.Context, input io.Reader, limit int, name string, args ...string) ([]byte, error) {
	return runFiles(ctx, input, limit, nil, nil, nil, name, args...)
}

// RunObserved copies child stderr and uncaptured stdout to serial when serial
// is set. Captured stdout is returned to the caller and is copied to serial
// only after a failure. The error never includes command text.
func RunObserved(ctx context.Context, input io.Reader, limit int, serial io.Writer, name string, args ...string) ([]byte, error) {
	return runFiles(ctx, input, limit, nil, nil, serial, name, args...)
}

// RunFiles passes only the already-validated open disk descriptors to a child.
// Serial output stays on the info allowlist.
func RunFiles(ctx context.Context, files []*os.File, name string, args ...string) ([]byte, error) {
	return RunFilesLogged(ctx, files, "info", name, args...)
}

// RunFilesLogged applies the frozen guest log level to QEMU serial output.
// Only debug disables the allowlist. Any other value stays filtered.
func RunFilesLogged(ctx context.Context, files []*os.File, level string, name string, args ...string) ([]byte, error) {
	return runFiles(ctx, nil, 0, files, &diagnosticWriter{destination: os.Stdout, unfiltered: level == "debug"}, nil, name, args...)
}

func runFiles(ctx context.Context, input io.Reader, limit int, files []*os.File, diagnostic io.Writer, serial io.Writer, name string, args ...string) ([]byte, error) {
	if limit < 0 || limit > 2*1024*1024 {
		return nil, ErrCommand
	}
	command := exec.CommandContext(ctx, name, args...)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Stdin = input
	command.ExtraFiles = files
	output := &boundedOutput{limit: limit, abort: func() { _ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }}
	if limit > 0 {
		command.Stdout = output
	} else if diagnostic != nil {
		command.Stdout = diagnostic
	} else if serial != nil {
		command.Stdout = serial
	}
	if serial != nil {
		command.Stderr = serial
	}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = 5 * time.Second
	if command.Start() != nil {
		return nil, ErrCommand
	}
	pid := command.Process.Pid
	err := command.Wait()
	if reapGroup(pid) != nil {
		return nil, ErrCommand
	}
	if err != nil || ctx.Err() != nil {
		if serial != nil && limit > 0 && output.buffer.Len() > 0 {
			_, _ = serial.Write(output.buffer.Bytes())
		}
		return nil, ErrCommand
	}
	return output.buffer.Bytes(), nil
}

// reapGroup follows Wait: no live process or adopted zombie is left in the group.
func reapGroup(pid int) error {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	deadline := time.Now().Add(5 * time.Second)
	for {
		var status syscall.WaitStatus
		child, e := syscall.Wait4(-pid, &status, syscall.WNOHANG, nil)
		if e == syscall.ECHILD {
			return nil
		}
		if e != nil || time.Now().After(deadline) {
			return ErrCommand
		}
		if child == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
}
