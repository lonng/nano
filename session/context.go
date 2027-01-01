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

package session

import (
	"context"
	"sync/atomic"

	"github.com/nano-ecosystem/nano/scheduler"
)

// ErrorHandler handles errors returned from async continuations on the
// originating scheduler lane.
type ErrorHandler func(ctx context.Context, s *Session, route string, err error)

type requestMeta struct {
	session *Session
	mid     uint64
	route   string
	replied *atomic.Bool
	respond func(v any) error
}

type requestMetaKey struct{}

// WithRequestContext attaches immutable per-request metadata (Session, message
// ID, route, active Scheduler, and async error handler) to parent.
//
// Cluster dispatch calls WithRequestContext automatically for every incoming
// request or notification so synchronous responses, Result.Then continuations,
// middlewares, and location-transparent calls never rely on mutable
// connection-scoped message IDs.
func WithRequestContext(
	parent context.Context,
	s *Session,
	mid uint64,
	route string,
	sched scheduler.Scheduler,
	onError ErrorHandler,
) context.Context {
	if parent == nil {
		if s != nil {
			parent = s.Context()
		} else {
			parent = context.Background()
		}
	}
	if sched == nil {
		sched = scheduler.Global()
	}
	meta := requestMeta{
		session: s,
		mid:     mid,
		route:   route,
	}
	if mid != 0 {
		meta.replied = &atomic.Bool{}
	}
	return attachRequestMeta(parent, meta, sched, onError)
}

// WithCallContext attaches per-call metadata to parent and intercepts explicit
// Session.Respond(ctx, v) calls via respond instead of writing to the client
// network entity directly. Used by in-process and remote Call dispatch.
func WithCallContext(
	parent context.Context,
	s *Session,
	route string,
	sched scheduler.Scheduler,
	onError ErrorHandler,
	respond func(v any) error,
) context.Context {
	if parent == nil {
		if s != nil {
			parent = s.Context()
		} else {
			parent = context.Background()
		}
	}
	if sched == nil {
		sched = scheduler.Global()
	}
	meta := requestMeta{
		session: s,
		mid:     1,
		route:   route,
		replied: &atomic.Bool{},
		respond: respond,
	}
	return attachRequestMeta(parent, meta, sched, onError)
}

func attachRequestMeta(
	parent context.Context,
	meta requestMeta,
	sched scheduler.Scheduler,
	onError ErrorHandler,
) context.Context {
	ctx := scheduler.WithScheduler(parent, sched)
	var reqCtx context.Context
	if onError != nil {
		ctx = scheduler.WithAsyncErrorHandler(ctx, func(err error) {
			onError(reqCtx, meta.session, meta.route, err)
		})
	}
	reqCtx = context.WithValue(ctx, requestMetaKey{}, meta)
	return reqCtx
}

func requestMetaFromContext(ctx context.Context) (requestMeta, bool) {
	if ctx == nil {
		return requestMeta{}, false
	}
	meta, ok := ctx.Value(requestMetaKey{}).(requestMeta)
	return meta, ok
}

// FromContext extracts the *Session attached to ctx by WithRequestContext.
func FromContext(ctx context.Context) (*Session, bool) {
	meta, ok := requestMetaFromContext(ctx)
	if !ok || meta.session == nil {
		return nil, false
	}
	return meta.session, true
}

// MIDFromContext returns the read-only immutable request message ID attached
// to ctx (for logging, tracing, or diagnostics), or (0, false) if absent.
func MIDFromContext(ctx context.Context) (uint64, bool) {
	meta, ok := requestMetaFromContext(ctx)
	return meta.mid, ok
}

// RouteFromContext returns the Nano route attached to ctx, or "".
func RouteFromContext(ctx context.Context) string {
	meta, _ := requestMetaFromContext(ctx)
	return meta.route
}
