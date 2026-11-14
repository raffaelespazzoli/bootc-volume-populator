package appliance

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRuntimeTeardownOrder(t *testing.T) {
	for _, first := range []string{"qemu", "helper"} {
		t.Run(first, func(t *testing.T) {
			qemu, helper := make(chan error), make(chan error)
			done := make(chan error, 1)
			go func() { done <- waitRuntime(context.Background(), qemu, helper, time.Second) }()
			// Unbuffered sends make the observed ordering deterministic.
			if first == "qemu" {
				qemu <- nil
				helper <- nil
			} else {
				helper <- nil
				qemu <- nil
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRuntimeRejectsEarlyHelperLossAndStuckTeardown(t *testing.T) {
	for _, first := range []string{"qemu", "helper"} {
		t.Run(first, func(t *testing.T) {
			qemu, helper := make(chan error, 1), make(chan error, 1)
			if first == "qemu" {
				qemu <- nil
			} else {
				helper <- nil
			}
			if waitRuntime(context.Background(), qemu, helper, 10*time.Millisecond) == nil {
				t.Fatal("accepted missing peer cessation")
			}
		})
	}
}

func TestRuntimeRejectsEveryNonzeroExitOrdering(t *testing.T) {
	for _, failed := range []string{"qemu", "helper"} {
		for _, first := range []string{"qemu", "helper"} {
			t.Run(failed+"-fails-"+first+"-first", func(t *testing.T) {
				qemu, helper := make(chan error), make(chan error)
				done := make(chan error, 1)
				go func() { done <- waitRuntime(context.Background(), qemu, helper, time.Second) }()
				failure := errors.New("process failed")
				if first == failed {
					if first == "qemu" {
						qemu <- failure
					} else {
						helper <- failure
					}
				} else if first == "qemu" {
					qemu <- nil
					helper <- failure
				} else {
					helper <- nil
					qemu <- failure
				}
				if <-done == nil {
					t.Fatal("accepted nonzero process exit")
				}
			})
		}
	}
}

func TestRuntimeDeadlineDominatesReadySuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	qemu, helper := make(chan error, 1), make(chan error, 1)
	qemu <- nil
	helper <- nil
	if waitRuntime(ctx, qemu, helper, time.Second) == nil {
		t.Fatal("accepted cancelled runtime")
	}
	ctx, cancel = context.WithCancel(context.Background())
	qemu, helper = make(chan error), make(chan error)
	done := make(chan error, 1)
	go func() { done <- waitRuntime(ctx, qemu, helper, time.Second) }()
	helper <- nil
	cancel()
	if <-done == nil {
		t.Fatal("accepted cancellation during teardown")
	}
}

func TestRuntimeAcceptsDelayedZeroExitTeardown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	qemu, helper := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := RunFiles(ctx, nil, "/bin/sh", "-c", "sleep 1.25; exit 0")
		qemu <- err
	}()
	// A normal helper disconnect can precede QEMU Wait by more than one second.
	_, err := Run(ctx, nil, 0, "/bin/true")
	helper <- err
	if err := waitRuntime(ctx, qemu, helper, runtimeTeardownGrace); err != nil {
		t.Fatal("cancelled a successful delayed process teardown", err)
	}
}

func TestRuntimeRequestDeadlineBoundsTeardownGrace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	qemu, helper := make(chan error, 1), make(chan error, 1)
	helper <- nil
	started := time.Now()
	if waitRuntime(ctx, qemu, helper, runtimeTeardownGrace) == nil {
		t.Fatal("accepted missing QEMU cessation at deadline")
	}
	if time.Since(started) > time.Second {
		t.Fatal("teardown grace extended the request deadline")
	}
}
