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

import "context"

type (
	schedulerContextKey    struct{}
	errorHandlerContextKey struct{}
)

// AsyncErrorHandler handles errors or recovered panics from Result.Then
// callbacks running on a scheduler lane.
type AsyncErrorHandler func(err error)

// WithScheduler returns a derived context carrying s as the active execution
// Scheduler.
func WithScheduler(ctx context.Context, s Scheduler) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if s == nil {
		s = Global()
	}
	return context.WithValue(ctx, schedulerContextKey{}, s)
}

// FromContext returns the Scheduler attached to ctx, or Global() when none is
// present.
func FromContext(ctx context.Context) Scheduler {
	if ctx != nil {
		if s, ok := ctx.Value(schedulerContextKey{}).(Scheduler); ok && s != nil {
			return s
		}
	}
	return Global()
}

// LaneIDFromContext returns the serial lane identifier of the Scheduler
// attached to ctx, or "" if none is attached or the scheduler is concurrent.
func LaneIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if s, ok := ctx.Value(schedulerContextKey{}).(Scheduler); ok && s != nil {
		return LaneID(s)
	}
	return ""
}

// PostContext schedules task onto the Scheduler carried by ctx (or onto Global
// if ctx does not carry one).
func PostContext(ctx context.Context, task Task) {
	FromContext(ctx).Schedule(task)
}

// WithAsyncErrorHandler attaches an error handler invoked when Result.Then
// callbacks return a non-nil error or panic.
func WithAsyncErrorHandler(ctx context.Context, fn AsyncErrorHandler) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, errorHandlerContextKey{}, fn)
}

func asyncErrorHandlerFromContext(ctx context.Context) AsyncErrorHandler {
	if ctx == nil {
		return nil
	}
	fn, _ := ctx.Value(errorHandlerContextKey{}).(AsyncErrorHandler)
	return fn
}
