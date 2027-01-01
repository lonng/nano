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

package cluster

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type inlineScheduler struct{}

func (inlineScheduler) Schedule(task scheduler.Task) {
	task()
}

var errBoom = errors.New("boom")

type ErrorTestComponent struct {
	component.Base
	okCalled bool
}

func (c *ErrorTestComponent) Fail(_ context.Context, _ *session.Session, _ []byte) error {
	return errBoom
}

func (c *ErrorTestComponent) Panic(_ context.Context, _ *session.Session, _ []byte) error {
	panic("unexpected nil deref")
}

func (c *ErrorTestComponent) OK(ctx context.Context, s *session.Session, _ []byte) error {
	c.okCalled = true
	return s.Respond(ctx, "ok")
}

func setupInlineErrorHandler(t *testing.T) (*Handler, *ErrorTestComponent, *session.Session, *nanotest.NetworkEntity) {
	t.Helper()
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	comp := &ErrorTestComponent{}
	if err := h.register(comp, []component.Option{
		component.WithName("errtest"),
		component.WithSchedulerResolver(func(_ *session.Session) scheduler.Scheduler { return inlineScheduler{} }),
	}); err != nil {
		t.Fatalf("register component failed: %v", err)
	}
	s, entity := nanotest.NewSession()
	return h, comp, s, entity
}

func TestErrorHandlerInvokedOnHandlerError(t *testing.T) {
	prev := env.ErrorHandler
	t.Cleanup(func() { env.ErrorHandler = prev })

	h, _, s, entity := setupInlineErrorHandler(t)

	var gotRoute string
	var gotErr error
	env.ErrorHandler = func(ctx context.Context, sess *session.Session, route string, err error) {
		gotRoute = route
		gotErr = err
		_ = sess.Respond(ctx, "handled:"+err.Error())
	}

	handler := h.localHandlers["errtest.Fail"]
	h.localProcess(handler, 1, s, &message.Message{
		Type:  message.Request,
		ID:    1,
		Route: "errtest.Fail",
	})

	if gotRoute != "errtest.Fail" {
		t.Fatalf("route = %q, want errtest.Fail", gotRoute)
	}
	if !errors.Is(gotErr, errBoom) {
		t.Fatalf("err = %v, want %v", gotErr, errBoom)
	}
	if resp, _ := entity.LastResponse().(string); resp != "handled:boom" {
		t.Fatalf("LastResponse() = %v, want handled:boom", entity.LastResponse())
	}
}

func TestHandlerPanicRecoveredAndRoutedToErrorHandler(t *testing.T) {
	prev := env.ErrorHandler
	t.Cleanup(func() { env.ErrorHandler = prev })

	h, comp, s, entity := setupInlineErrorHandler(t)

	var gotRoute string
	var gotErr error
	env.ErrorHandler = func(ctx context.Context, sess *session.Session, route string, err error) {
		gotRoute = route
		gotErr = err
		_ = sess.Respond(ctx, "recovered")
	}

	panicHandler := h.localHandlers["errtest.Panic"]
	h.localProcess(panicHandler, 2, s, &message.Message{
		Type:  message.Request,
		ID:    2,
		Route: "errtest.Panic",
	})

	if gotRoute != "errtest.Panic" {
		t.Fatalf("route = %q, want errtest.Panic", gotRoute)
	}
	if gotErr == nil || !strings.Contains(gotErr.Error(), "unexpected nil deref") {
		t.Fatalf("expected recovered panic error, got %v", gotErr)
	}
	if resp, _ := entity.LastResponse().(string); resp != "recovered" {
		t.Fatalf("LastResponse() = %v, want recovered", entity.LastResponse())
	}

	// Subsequent requests continue to execute cleanly after a panic.
	okHandler := h.localHandlers["errtest.OK"]
	h.localProcess(okHandler, 3, s, &message.Message{
		Type:  message.Request,
		ID:    3,
		Route: "errtest.OK",
	})
	if !comp.okCalled {
		t.Fatal("expected subsequent OK handler to execute after panic")
	}
	if resp, _ := entity.LastResponse().(string); resp != "ok" {
		t.Fatalf("LastResponse() = %v, want ok", entity.LastResponse())
	}
}

func TestHandlerPanicRecoveredWithoutErrorHandler(t *testing.T) {
	prev := env.ErrorHandler
	t.Cleanup(func() { env.ErrorHandler = prev })
	env.ErrorHandler = nil

	h, comp, s, _ := setupInlineErrorHandler(t)

	panicHandler := h.localHandlers["errtest.Panic"]
	h.localProcess(panicHandler, 1, s, &message.Message{
		Type:  message.Request,
		ID:    1,
		Route: "errtest.Panic",
	})

	okHandler := h.localHandlers["errtest.OK"]
	h.localProcess(okHandler, 2, s, &message.Message{
		Type:  message.Request,
		ID:    2,
		Route: "errtest.OK",
	})
	if !comp.okCalled {
		t.Fatal("expected subsequent OK handler to execute when ErrorHandler is nil")
	}
}
