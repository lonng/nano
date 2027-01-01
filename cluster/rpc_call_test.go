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
	"strings"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/benchmark/testdata"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

type CallTestComponent struct {
	component.Base
}

func (c *CallTestComponent) Echo(_ context.Context, s *session.Session, req *testdata.Ping) (*testdata.Pong, error) {
	return &testdata.Pong{
		Content: req.Content + ":uid=" + string(rune('0'+s.UID())),
	}, nil
}

func (c *CallTestComponent) Fail(_ context.Context, _ *session.Session, _ *testdata.Ping) error {
	return errors.New("insufficient gold")
}

func (c *CallTestComponent) Raw(_ context.Context, _ *session.Session, data []byte) ([]byte, error) {
	return append([]byte("echo:"), data...), nil
}

func TestSessionLocalCallAndRPCErrors(t *testing.T) {
	node := &Node{
		sessions: make(map[int64]*session.Session),
	}
	h := NewHandler(node, nil)
	node.handler = h
	if err := h.register(&CallTestComponent{}, []component.Option{component.WithName("calc")}); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	c1, c2 := net.Pipe()
	defer func() {
		_ = c1.Close()
		_ = c2.Close()
	}()
	a := newAgent(c1, nil, h.remoteProcess, h.callProcess)
	if err := a.session.Bind(7); err != nil {
		t.Fatal(err)
	}

	// Local typed Call succeeds without deadlocking the scheduler.
	var pong testdata.Pong
	localCtx := scheduler.WithScheduler(context.Background(), scheduler.Global())
	if err := a.session.Call(localCtx, "calc.Echo", &testdata.Ping{Content: "hello"}, &pong); err != nil {
		t.Fatalf("local Call failed: %v", err)
	}
	if pong.Content != "hello:uid=7" {
		t.Fatalf("pong.Content = %q, want %q", pong.Content, "hello:uid=7")
	}

	// Local raw []byte Call succeeds.
	var raw []byte
	if err := a.session.Call(localCtx, "calc.Raw", []byte("abc"), &raw); err != nil {
		t.Fatalf("local raw Call failed: %v", err)
	}
	if string(raw) != "echo:abc" {
		t.Fatalf("raw reply = %q, want echo:abc", string(raw))
	}

	// Local Call propagates handler error back to the caller.
	if err := a.session.Call(localCtx, "calc.Fail", &testdata.Ping{}, nil); err == nil || !strings.Contains(err.Error(), "insufficient gold") {
		t.Fatalf("expected 'insufficient gold' error, got %v", err)
	}

	// Session.RPC now surfaces routing errors instead of silently returning nil.
	if err := a.session.Notify("unknown.Method", &testdata.Ping{}); err == nil {
		t.Fatal("expected error from RPC to unknown service")
	}

	// Nil entity returns ErrCallUnsupported.
	if err := session.New(nil).Call(context.Background(), "calc.Echo", nil, nil); !errors.Is(err, session.ErrCallUnsupported) {
		t.Fatalf("expected ErrCallUnsupported, got %v", err)
	}
}

func TestSessionRemoteCallOverGRPC(t *testing.T) {
	// Start a backend gRPC Member server hosting CallTestComponent on an inline scheduler.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	backendNode := &Node{
		ServiceAddr: ln.Addr().String(),
		sessions:    make(map[int64]*session.Session),
		rpcClient:   newRPCClient(),
	}
	defer backendNode.rpcClient.closePool()
	backendNode.handler = NewHandler(backendNode, nil)
	if err := backendNode.handler.register(&CallTestComponent{}, []component.Option{
		component.WithName("remote"),
		component.WithSchedulerResolver(func(_ *session.Session) scheduler.Scheduler { return inlineScheduler{} }),
	}); err != nil {
		t.Fatalf("register backend component failed: %v", err)
	}

	// Pre-populate session 4242 on backend.
	backendSess := session.NewWithID(4242, &acceptor{sid: 4242, edgeAddr: "edge-1"})
	backendNode.storeSession(backendSess)

	grpcSrv := grpc.NewServer()
	clusterpb.RegisterMemberServer(grpcSrv, backendNode)
	go func() { _ = grpcSrv.Serve(ln) }()
	defer grpcSrv.Stop()

	// Create a gate node aware of the backend service.
	gateNode := &Node{
		ServiceAddr: "127.0.0.1:19000",
		sessions:    make(map[int64]*session.Session),
		rpcClient:   newRPCClient(),
	}
	defer gateNode.rpcClient.closePool()
	gateNode.handler = NewHandler(gateNode, nil)
	gateNode.handler.addRemoteService(&clusterpb.MemberInfo{
		Label:       "backend",
		ServiceAddr: ln.Addr().String(),
		Services:    []string{"remote"},
	})

	c1, c2 := net.Pipe()
	defer func() {
		_ = c1.Close()
		_ = c2.Close()
	}()
	a := newAgent(c1, nil, gateNode.handler.remoteProcess, gateNode.handler.callProcess)
	a.session = session.NewWithID(4242, a)
	if err := a.session.Bind(5); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var pong testdata.Pong
	if err := a.session.Call(ctx, "remote.Echo", &testdata.Ping{Content: "rpc"}, &pong); err != nil {
		t.Fatalf("remote Call failed: %v", err)
	}
	if pong.Content != "rpc:uid=5" {
		t.Fatalf("remote pong.Content = %q, want %q", pong.Content, "rpc:uid=5")
	}

	if err := a.session.Call(ctx, "remote.Fail", &testdata.Ping{}, nil); err == nil || !strings.Contains(err.Error(), "insufficient gold") {
		t.Fatalf("expected remote error 'insufficient gold', got %v", err)
	}
}
