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

package nano

import (
	"context"
	"reflect"

	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

// Async executes fn in a background goroutine without blocking the caller's
// scheduler lane and immediately returns a typed *scheduler.Result[T].
//
// Inside per-UID/per-session lanes or concurrent components, wait in
// straight-line code with val, err := res.Await(ctx). Inside single-lane
// components (global or room lanes), consume the typed value back on the exact
// originating serial lane with res.Then(func(val T, err error) error { ... }).
func Async[T any](ctx context.Context, fn func(ctx context.Context) (T, error)) *scheduler.Result[T] {
	return scheduler.Async(ctx, fn)
}

// Call performs a location-transparent, typed, session-scoped request-response
// call to route.
//
// When route is hosted in the current process (Unified mode or co-located
// components), Call dispatches onto the target component's configured
// scheduler lane (running inline automatically when already on the same lane
// to prevent self-deadlock). When route is hosted on a remote Domain node,
// Call transparently forwards over gRPC with ctx deadline/cancellation, UID,
// session state, and sticky routing.
//
// Resp may be a pointer to a response struct (e.g. *DeductResp), a struct
// value, or []byte.
func Call[Resp any](ctx context.Context, s *session.Session, route string, req any) (Resp, error) {
	var zero Resp
	if s == nil {
		return zero, session.ErrNilSession
	}

	respType := reflect.TypeFor[Resp]()
	if respType.Kind() == reflect.Pointer {
		target := reflect.New(respType.Elem()).Interface()
		if err := s.Call(ctx, route, req, target); err != nil {
			return zero, err
		}
		return target.(Resp), nil
	}

	var out Resp
	if err := s.Call(ctx, route, req, &out); err != nil {
		return zero, err
	}
	return out, nil
}

// CallAsync performs a location-transparent, typed, asynchronous call to route
// and immediately returns a *scheduler.Result[Resp].
//
// Use CallAsync to fan out parallel calls across local or remote components
// and collect them via Await(ctx), or attach a non-blocking continuation via
// Then(...) that automatically runs back on the originating serial lane.
func CallAsync[Resp any](ctx context.Context, s *session.Session, route string, req any) *scheduler.Result[Resp] {
	return scheduler.Async(ctx, func(wctx context.Context) (Resp, error) {
		return Call[Resp](wctx, s, route, req)
	})
}
