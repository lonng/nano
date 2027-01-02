package env

import (
	"context"
	"sync/atomic"
)

type run struct {
	ctx  context.Context
	stop context.CancelFunc
}

var active atomic.Pointer[run]

// BeginRun claims the single Listen slot. A nil release function indicates
// that another server still owns the slot, including during its teardown.
func BeginRun() (release func()) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{ctx, cancel}
	if !active.CompareAndSwap(nil, r) {
		cancel()
		return nil
	}
	return func() {
		cancel()
		active.CompareAndSwap(r, nil)
	}
}

// Done returns the current run's stop signal, or nil outside Listen.
// Long-lived consumers capture it once so they never follow a later run.
func Done() <-chan struct{} {
	if r := active.Load(); r != nil {
		return r.ctx.Done()
	}
	return nil
}

// Shutdown requests shutdown of the observed run only.
func Shutdown() {
	if r := active.Load(); r != nil {
		r.stop()
	}
}
