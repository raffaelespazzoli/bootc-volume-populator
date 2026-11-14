package appliance

import (
	"context"
	"time"
)

// QEMU may still be draining I/O and closing its process after virtiofsd's
// normal zero-exit disconnect. The target measured more than one second here.
// This bounded rendezvous never overrides the request deadline or accepts a
// nonzero process exit; a missing peer still fails and cancels both groups.
const runtimeTeardownGrace = 5 * time.Second

// waitRuntime treats a zero helper EOF and zero QEMU exit as a bounded teardown
// pair. Neither zero exit alone authorizes launcher success. In particular,
// helper loss while QEMU keeps running cancels the runtime after this short grace.
func waitRuntime(ctx context.Context, qemu, helper <-chan error, grace time.Duration) error {
	if ctx.Err() != nil {
		return ErrCommand
	}
	waitPeer := func(peer <-chan error) error {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case err := <-peer:
			if err != nil || ctx.Err() != nil {
				return ErrCommand
			}
			return nil
		case <-ctx.Done():
			return ErrCommand
		case <-timer.C:
			return ErrCommand
		}
	}
	select {
	case err := <-qemu:
		if err != nil || ctx.Err() != nil {
			return ErrCommand
		}
		if helper != nil {
			return waitPeer(helper)
		}
		return nil
	case err := <-helper:
		if err != nil || ctx.Err() != nil {
			return ErrCommand
		}
		return waitPeer(qemu)
	case <-ctx.Done():
		return ErrCommand
	}
}
