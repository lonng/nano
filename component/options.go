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

package component

import (
	"strconv"

	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

// SchedulerMode determines which execution domain runs a Service's handlers
// and SessionCloser callbacks.
type SchedulerMode int

const (
	// SchedulerGlobal executes handlers sequentially on Nano's single global
	// main logic goroutine (default).
	SchedulerGlobal SchedulerMode = iota

	// SchedulerDedicated assigns a dedicated scheduler.Lane goroutine owned by
	// this Service. Handlers execute concurrently with other services while
	// remaining strictly serial and lock-free inside this Service.
	SchedulerDedicated

	// SchedulerKeyed partitions execution across per-entity serial lanes backed
	// by a managed scheduler.KeyedQueue[string]. Distinct entity keys run in
	// parallel across CPU cores while requests for the same key execute
	// strictly in FIFO order with zero manual locking.
	SchedulerKeyed

	// SchedulerConcurrent runs every incoming request for this Service in its
	// own goroutine with no serial lane bottleneck. Ideal for stateless,
	// I/O-bound services.
	SchedulerConcurrent

	// SchedulerResolver delegates lane resolution to a user-provided function
	// returning a scheduler.Scheduler for each session.
	SchedulerResolver
)

type (
	// KeyFunc derives a partition key for a session when using
	// WithKeyedScheduler (for example, returning a room ID, match ID, or UID).
	// Returning an empty string safely falls back to the session's unique ID.
	KeyFunc func(s *session.Session) string

	// SchedulerResolverFunc resolves a custom scheduler.Scheduler for s.
	SchedulerResolverFunc func(s *session.Session) scheduler.Scheduler

	options struct {
		name          string
		nameFunc      func(string) string
		schedMode     SchedulerMode
		keyFn         KeyFunc
		schedResolver SchedulerResolverFunc
	}

	// Option configures how a Component is registered as a Service.
	Option func(options *options)
)

// WithName overrides the default service name derived from the component's Go
// type name.
func WithName(name string) Option {
	return func(opt *options) {
		opt.name = name
	}
}

// WithNameFunc transforms each exported handler method name before registration
// (for example, strings.ToLower or strings.ToUpper).
func WithNameFunc(fn func(string) string) Option {
	return func(opt *options) {
		opt.nameFunc = fn
	}
}

// WithDedicatedScheduler gives this component its own dedicated serial
// execution Lane. Requests run in parallel with other components while staying
// strictly sequential and lock-free inside this component. The Lane is
// automatically drained and closed during Node.Shutdown.
func WithDedicatedScheduler() Option {
	return func(opt *options) {
		opt.schedMode = SchedulerDedicated
	}
}

// WithKeyedScheduler partitions this component across per-entity serial lanes
// backed by a managed scheduler.KeyedQueue[string].
//
// Requests with distinct keys execute concurrently across CPU cores, while all
// requests and SessionCloser callbacks sharing the same key execute strictly in
// FIFO order without manual locks. Idle entity lanes are reclaimed
// automatically and drained cleanly during Node.Shutdown.
func WithKeyedScheduler(keyFn KeyFunc) Option {
	return func(opt *options) {
		opt.schedMode = SchedulerKeyed
		opt.keyFn = keyFn
	}
}

// WithSessionScheduler partitions this component by session ID so requests from
// distinct client sessions run in parallel while every request for the same
// session executes strictly in order.
func WithSessionScheduler() Option {
	return WithKeyedScheduler(func(s *session.Session) string {
		if s == nil {
			return ""
		}
		return "sid:" + strconv.FormatInt(s.ID(), 10)
	})
}

// WithUIDScheduler partitions this component by bound user ID (falling back to
// session ID when the session is not yet bound). All requests for a given
// player run strictly sequentially while distinct players scale across cores,
// allowing straight-line DB/HTTP/RPC calls without blocking other players.
func WithUIDScheduler() Option {
	return WithKeyedScheduler(func(s *session.Session) string {
		if s == nil {
			return ""
		}
		if uid := s.UID(); uid > 0 {
			return "uid:" + strconv.FormatInt(uid, 10)
		}
		return "sid:" + strconv.FormatInt(s.ID(), 10)
	})
}

// WithConcurrent executes each incoming request for this component in its own
// goroutine without a serial lane. Use this for stateless, I/O-bound services.
func WithConcurrent() Option {
	return func(opt *options) {
		opt.schedMode = SchedulerConcurrent
	}
}

// WithSchedulerResolver binds the service to a type-safe custom scheduler
// resolver. If fn returns nil for a session, execution falls back to the global
// scheduler.
func WithSchedulerResolver(fn SchedulerResolverFunc) Option {
	return func(opt *options) {
		opt.schedMode = SchedulerResolver
		opt.schedResolver = fn
	}
}
