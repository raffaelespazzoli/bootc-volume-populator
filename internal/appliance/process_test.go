//go:build linux

package appliance

import (
	"context"
	"syscall"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	out, e := Run(context.Background(), nil, 10, "/bin/sh", "-c", "printf hello")
	if e != nil || string(out) != "hello" {
		t.Fatalf("result %q %v", out, e)
	}
	if _, e = Run(context.Background(), nil, 2, "/bin/sh", "-c", "printf secret"); e != ErrCommand {
		t.Fatal("unbounded output")
	}
	if _, e = Run(context.Background(), nil, 10, "/bin/sh", "-c", "echo secret >&2; exit 3"); e != ErrCommand {
		t.Fatal("exit failure")
	}
}

func TestRunCancellation(t *testing.T) {
	if e := EnableSubreaper(); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, e := Run(ctx, nil, 10, "/bin/sh", "-c", "sleep 30 & wait"); e != ErrCommand {
		t.Fatal("cancellation accepted")
	}
	if time.Since(started) > 6*time.Second {
		t.Fatal("unbounded shutdown")
	}
}

func TestRunReapsBackgroundChild(t *testing.T) {
	if e := EnableSubreaper(); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, e := Run(ctx, nil, 10, "/bin/sh", "-c", "sleep 30 & exit 0"); e != ErrCommand {
		t.Fatal("leader exit masked active child")
	}
	var status syscall.WaitStatus
	if _, e := syscall.Wait4(-1, &status, syscall.WNOHANG, nil); e != syscall.ECHILD {
		t.Fatalf("unreaped child: %v", e)
	}
}

func TestRunOutputLimitStopsProducer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := time.Now()
	if _, e := Run(ctx, nil, 8, "/bin/sh", "-c", "while :; do printf secret-secret; done"); e != ErrCommand {
		t.Fatal("overflow accepted")
	}
	if time.Since(started) > time.Second {
		t.Fatal("output limit failed to stop producer")
	}
}
