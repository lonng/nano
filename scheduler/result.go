// Copyright (c) nano Authors. All Rights Reserved.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package scheduler

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"

	"github.com/nano-ecosystem/nano/internal/log"
)

// ErrNilAsyncFunc is returned when Async is invoked with a nil function.
var ErrNilAsyncFunc = errors.New("scheduler: nil async function")

var closedDoneCh = func() chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}()

// Result represents the eventual typed outcome (T, error) of an asynchronous
// operation.
//
// Result supports two ergonomic, race-free consumption styles:
//   - Straight-line wait in keyed/concurrent lanes via Await(ctx)
//   - Non-blocking continuation marshaled back onto the originating serial lane
//     via Then(fn) or ThenMap(res, fn)
type Result[T any] struct {
	ctx     context.Context
	sched   Scheduler
	onError AsyncErrorHandler

	done chan struct{}

	mu        sync.Mutex
	completed bool
	val       T
	err       error
	callbacks []func(T, error) error
}

// ReadyResult creates an already-completed Result holding (val, err) bound to
// ctx's Scheduler.
func ReadyResult[T any](ctx context.Context, val T, err error) *Result[T] {
	if ctx == nil {
		ctx = context.Background()
	}
	return &Result[T]{
		ctx:       ctx,
		sched:     FromContext(ctx),
		onError:   asyncErrorHandlerFromContext(ctx),
		done:      closedDoneCh,
		completed: true,
		val:       val,
		err:       err,
	}
}

// Async executes fn in a background goroutine without stalling the caller's
// scheduler lane and immediately returns a typed *Result[T].
//
// The Result remembers the Scheduler and AsyncErrorHandler carried by ctx so
// any continuation attached via Then or ThenMap runs back on the exact
// originating serial lane. Panics inside fn are recovered and delivered as
// errors.
func Async[T any](ctx context.Context, fn func(ctx context.Context) (T, error)) *Result[T] {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		var zero T
		return ReadyResult(ctx, zero, ErrNilAsyncFunc)
	}

	r := &Result[T]{
		ctx:     ctx,
		sched:   FromContext(ctx),
		onError: asyncErrorHandlerFromContext(ctx),
		done:    make(chan struct{}),
	}

	go func() {
		var (
			val T
			err error
		)
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					log.Println(fmt.Sprintf("Async task panicked: %+v\n%s", rec, debug.Stack()))
					err = fmt.Errorf("scheduler: async task panicked: %v", rec)
				}
			}()
			val, err = fn(ctx)
		}()
		r.resolve(val, err)
	}()

	return r
}

func (r *Result[T]) resolve(val T, err error) {
	r.mu.Lock()
	if r.completed {
		r.mu.Unlock()
		return
	}
	r.val = val
	r.err = err
	r.completed = true
	cbs := r.callbacks
	r.callbacks = nil
	r.mu.Unlock()

	close(r.done)

	for _, cb := range cbs {
		r.dispatchCallback(cb, val, err)
	}
}

func (r *Result[T]) dispatchCallback(cb func(T, error) error, val T, err error) {
	sched := r.sched
	if sched == nil {
		sched = Global()
	}
	onError := r.onError

	sched.Schedule(func() {
		var cbErr error
		panicked := false
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					panicked = true
					log.Println(fmt.Sprintf("Result.Then callback panicked: %+v\n%s", rec, debug.Stack()))
					cbErr = fmt.Errorf("scheduler: async continuation panicked: %v", rec)
				}
			}()
			cbErr = cb(val, err)
		}()

		if cbErr != nil {
			if onError != nil {
				onError(cbErr)
			} else if !panicked {
				log.Println(fmt.Sprintf("Result.Then callback returned error: %+v", cbErr))
			}
		}
	})
}

// Done returns a channel that is closed once the Result completes.
func (r *Result[T]) Done() <-chan struct{} {
	return r.done
}

// Await blocks until the Result completes or ctx is canceled, returning the
// typed value and error. Ideal inside per-UID/per-session lanes and concurrent
// components to fan out multiple Async/CallAsync operations and collect them in
// straight-line code without callbacks.
func (r *Result[T]) Await(ctx context.Context) (T, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-r.done:
		return r.val, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// Then registers fn to run back on the originating serial Scheduler lane once
// the Result completes. If the Result has already completed, fn is scheduled
// immediately onto that lane.
//
// Inside fn, component or entity state owned by the originating lane can be
// mutated safely without manual locking. Returning a non-nil error invokes the
// AsyncErrorHandler carried by ctx (for example, Nano's WithErrorHandler).
func (r *Result[T]) Then(fn func(val T, err error) error) *Result[T] {
	if fn == nil {
		return r
	}
	r.mu.Lock()
	if r.completed {
		val, err := r.val, r.err
		r.mu.Unlock()
		r.dispatchCallback(fn, val, err)
		return r
	}
	r.callbacks = append(r.callbacks, fn)
	r.mu.Unlock()
	return r
}

// ThenMap chains a typed transformation on top of r, executing fn on r's
// originating serial lane once r succeeds and returning a *Result[U]. If r
// fails, fn is skipped and the error propagates to the returned Result[U].
func ThenMap[T, U any](r *Result[T], fn func(val T) (U, error)) *Result[U] {
	if r == nil {
		var zero U
		return ReadyResult(context.Background(), zero, ErrNilAsyncFunc)
	}
	next := &Result[U]{
		ctx:     r.ctx,
		sched:   r.sched,
		onError: r.onError,
		done:    make(chan struct{}),
	}

	r.Then(func(val T, err error) error {
		if err != nil {
			var zero U
			next.resolve(zero, err)
			return nil
		}
		if fn == nil {
			var zero U
			next.resolve(zero, ErrNilAsyncFunc)
			return nil
		}
		out, mapErr := fn(val)
		next.resolve(out, mapErr)
		return nil
	})

	return next
}
