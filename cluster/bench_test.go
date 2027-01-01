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
	"net"
	"testing"

	"github.com/nano-ecosystem/nano/benchmark/testdata"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type BenchComp struct {
	component.Base
}

func (c *BenchComp) Echo(_ context.Context, _ *session.Session, req *testdata.Ping) (*testdata.Pong, error) {
	return &testdata.Pong{Content: req.Content}, nil
}

func (c *BenchComp) Raw(_ context.Context, _ *session.Session, raw []byte) ([]byte, error) {
	return raw, nil
}

func BenchmarkLocalProcessInline(b *testing.B) {
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	node.handler = h
	if err := h.register(&BenchComp{}, []component.Option{
		component.WithName("bench"),
		component.WithSchedulerResolver(func(_ *session.Session) scheduler.Scheduler { return inlineScheduler{} }),
	}); err != nil {
		b.Fatal(err)
	}

	ent := &captureNetEntity{}
	s := session.New(ent)
	payload, err := message.Serialize(&testdata.Ping{Content: "hello"})
	if err != nil {
		b.Fatal(err)
	}
	handler := h.localHandlers["bench.Echo"]
	msg := &message.Message{
		Type:  message.Request,
		ID:    1,
		Route: "bench.Echo",
		Data:  payload,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		h.localProcess(handler, 1, s, msg)
	}
}

func BenchmarkLocalCallSameLane(b *testing.B) {
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	node.handler = h
	if err := h.register(&BenchComp{}, []component.Option{
		component.WithName("bench"),
	}); err != nil {
		b.Fatal(err)
	}

	c1, c2 := net.Pipe()
	defer func() {
		_ = c1.Close()
		_ = c2.Close()
	}()
	a := newAgent(c1, nil, h.remoteProcess, h.callProcess)
	ctx := scheduler.WithScheduler(context.Background(), scheduler.Global())
	req := &testdata.Ping{Content: "hello"}
	var resp testdata.Pong

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := a.session.Call(ctx, "bench.Echo", req, &resp); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLocalCallCrossLane(b *testing.B) {
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	node.handler = h
	defer h.closeSchedulers()
	if err := h.register(&BenchComp{}, []component.Option{
		component.WithName("bench"),
		component.WithDedicatedScheduler(),
	}); err != nil {
		b.Fatal(err)
	}

	c1, c2 := net.Pipe()
	defer func() {
		_ = c1.Close()
		_ = c2.Close()
	}()
	a := newAgent(c1, nil, h.remoteProcess, h.callProcess)
	ctx := scheduler.WithScheduler(context.Background(), scheduler.Global())
	req := &testdata.Ping{Content: "hello"}
	var resp testdata.Pong

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := a.session.Call(ctx, "bench.Echo", req, &resp); err != nil {
			b.Fatal(err)
		}
	}
}
