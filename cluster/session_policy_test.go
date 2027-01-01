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
	"net"
	"reflect"
	"testing"

	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/session"
)

func TestAgentConfigurableWriteBacklog(t *testing.T) {
	prev := env.WriteBacklog
	t.Cleanup(func() { env.WriteBacklog = prev })

	env.WriteBacklog = 2
	c1, c2 := net.Pipe()
	defer func() {
		_ = c1.Close()
		_ = c2.Close()
	}()

	a := newAgent(c1, nil, nil, nil)
	if a.backlog != 2 {
		t.Fatalf("backlog = %d, want 2", a.backlog)
	}
	if err := a.Push("ev", []byte("1")); err != nil {
		t.Fatalf("first Push failed: %v", err)
	}
	if err := a.Push("ev", []byte("2")); err != nil {
		t.Fatalf("second Push failed: %v", err)
	}
	if err := a.Push("ev", []byte("3")); !errors.Is(err, ErrSendBufferFull) {
		t.Fatalf("third Push = %v, want ErrSendBufferFull", err)
	}
}

func TestAroundMiddlewareChainOrderAndErrorPropagation(t *testing.T) {
	prevErr := env.ErrorHandler
	t.Cleanup(func() {
		env.ErrorHandler = prevErr
	})

	h, _, s, entity := setupInlineErrorHandler(t)

	var order []string
	h.middlewares = []pipeline.Middleware{
		func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, sess *session.Session, msg *message.Message) error {
				order = append(order, "mw1:before")
				err := next(ctx, sess, msg)
				order = append(order, "mw1:after")
				return err
			}
		},
		func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, sess *session.Session, msg *message.Message) error {
				order = append(order, "mw2:before")
				err := next(ctx, sess, msg)
				order = append(order, "mw2:after")
				return err
			}
		},
	}

	okHandler := h.localHandlers["errtest.OK"]
	h.localProcess(okHandler, 1, s, &message.Message{
		Type:  message.Request,
		ID:    1,
		Route: "errtest.OK",
	})

	wantOrder := []string{"mw1:before", "mw2:before", "mw2:after", "mw1:after"}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("middleware order = %v, want %v", order, wantOrder)
	}
	if resp, _ := entity.LastResponse().(string); resp != "ok" {
		t.Fatalf("LastResponse() = %v, want ok", entity.LastResponse())
	}

	// Middleware can translate/intercept handler errors.
	var reported error
	env.ErrorHandler = func(_ context.Context, _ *session.Session, _ string, err error) {
		reported = err
	}
	translated := errors.New("translated error")
	h.middlewares = []pipeline.Middleware{
		func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, sess *session.Session, msg *message.Message) error {
				if err := next(ctx, sess, msg); err != nil {
					return translated
				}
				return nil
			}
		},
	}
	failHandler := h.localHandlers["errtest.Fail"]
	h.localProcess(failHandler, 2, s, &message.Message{
		Type:  message.Request,
		ID:    2,
		Route: "errtest.Fail",
	})
	if !errors.Is(reported, translated) {
		t.Fatalf("reported error = %v, want %v", reported, translated)
	}
}

func TestSingleSessionPolicyAndKickByUID(t *testing.T) {
	node := &Node{
		Options: Options{
			SingleSession:           true,
			SingleSessionKickReason: "logged in elsewhere",
		},
		sessions:    make(map[int64]*session.Session),
		uidSessions: make(map[int64]map[int64]*session.Session),
	}

	e1 := nanotest.NewNetworkEntity()
	s1 := session.New(e1)
	node.storeSession(s1)

	e2 := nanotest.NewNetworkEntity()
	s2 := session.New(e2)
	node.storeSession(s2)

	if err := s1.Bind(7001); err != nil {
		t.Fatal(err)
	}
	if got := node.SessionsByUID(7001); len(got) != 1 || got[0] != s1 {
		t.Fatalf("SessionsByUID(7001) = %v, want [s1]", got)
	}

	// Binding s2 to the same UID kicks s1 under SingleSession policy.
	if err := s2.Bind(7001); err != nil {
		t.Fatal(err)
	}
	if !e1.Kicked() || e1.KickReason() != "logged in elsewhere" {
		t.Fatalf("expected s1 kicked with reason, got kicked=%v reason=%q", e1.Kicked(), e1.KickReason())
	}
	if e2.Kicked() {
		t.Fatal("expected s2 to stay active")
	}
	if got := node.SessionsByUID(7001); len(got) != 1 || got[0] != s2 {
		t.Fatalf("SessionsByUID(7001) after replacement = %v, want [s2]", got)
	}

	// Explicit KickByUID kicks the active session.
	if err := node.KickByUID(7001, "admin kick"); err != nil {
		t.Fatalf("KickByUID failed: %v", err)
	}
	if !e2.Kicked() || e2.KickReason() != "admin kick" {
		t.Fatalf("expected s2 kicked by admin, got kicked=%v reason=%q", e2.Kicked(), e2.KickReason())
	}

	// Cleanup removes UID index cleanly.
	node.deleteSession(s2.ID())
	if got := node.SessionsByUID(7001); len(got) != 0 {
		t.Fatalf("expected empty UID index after deleteSession, got %v", got)
	}
}
