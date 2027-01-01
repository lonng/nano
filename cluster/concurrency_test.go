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
	"sync"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/benchmark/testdata"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type DedicatedRoomComp struct {
	component.Base
	members map[int64]bool // intentionally unlocked; owned by dedicated Lane
	closed  chan int64
	laneIDs chan string
}

func (c *DedicatedRoomComp) Join(ctx context.Context, s *session.Session, req *testdata.Ping) (*testdata.Pong, error) {
	c.members[s.ID()] = true
	if c.laneIDs != nil {
		c.laneIDs <- scheduler.LaneIDFromContext(ctx)
	}
	return &testdata.Pong{Content: "joined:" + req.Content}, nil
}

func (c *DedicatedRoomComp) AsyncJoin(ctx context.Context, s *session.Session, req *testdata.Ping) error {
	// Deliberately slow down the first request so replies complete out-of-order.
	delay := 5 * time.Millisecond
	if req.Content == "slow" {
		delay = 35 * time.Millisecond
	}
	scheduler.Async(ctx, func(_ context.Context) (string, error) {
		time.Sleep(delay)
		return "async:" + req.Content, nil
	}).Then(func(res string, err error) error {
		if err != nil {
			return err
		}
		// Mutate unlocked lane-owned state inside Then safely under -race.
		c.members[s.ID()] = true
		return s.Respond(ctx, &testdata.Pong{Content: res})
	})
	return nil
}

func (c *DedicatedRoomComp) Count(ctx context.Context, _ *session.Session, _ *testdata.Ping) (*testdata.Pong, error) {
	if c.laneIDs != nil {
		c.laneIDs <- scheduler.LaneIDFromContext(ctx)
	}
	return &testdata.Pong{Content: string(rune('0' + len(c.members)))}, nil
}

func (c *DedicatedRoomComp) SelfCall(ctx context.Context, s *session.Session, req *testdata.Ping) (*testdata.Pong, error) {
	// Same-lane local Call must run inline without self-deadlock.
	var out testdata.Pong
	if err := s.Call(ctx, "droom.Join", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *DedicatedRoomComp) OnSessionClosed(s *session.Session) {
	delete(c.members, s.ID())
	if c.closed != nil {
		c.closed <- s.ID()
	}
}

type WalletComp struct {
	component.Base
	balances map[int64]int // intentionally unlocked; owned by its dedicated Lane
}

func (c *WalletComp) Deduct(ctx context.Context, s *session.Session, req *testdata.Ping) (*testdata.Pong, error) {
	c.balances[s.UID()] -= 10
	s.Set("last_deduct", req.Content)
	return &testdata.Pong{Content: scheduler.LaneIDFromContext(ctx)}, nil
}

type ShopComp struct {
	component.Base
}

func (c *ShopComp) Buy(ctx context.Context, s *session.Session, req *testdata.Ping) (*testdata.Pong, error) {
	var walletResp testdata.Pong
	if err := s.Call(ctx, "wallet.Deduct", req, &walletResp); err != nil {
		return nil, err
	}
	return &testdata.Pong{Content: scheduler.LaneIDFromContext(ctx) + "->" + walletResp.Content}, nil
}

type ConcurrentComp struct {
	component.Base
	entered chan struct{}
	release chan struct{}
}

func (c *ConcurrentComp) Barrier(_ context.Context, _ *session.Session, req *testdata.Ping) (*testdata.Pong, error) {
	c.entered <- struct{}{}
	<-c.release
	return &testdata.Pong{Content: req.Content}, nil
}

type captureNetEntity struct {
	mu      sync.Mutex
	replies map[uint64][]byte
	replyCh chan uint64
	syncCnt int
}

func (e *captureNetEntity) ID() int64 { return 1 }
func (e *captureNetEntity) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}
}
func (e *captureNetEntity) Push(string, any) error   { return nil }
func (e *captureNetEntity) Notify(string, any) error { return nil }
func (e *captureNetEntity) Close() error             { return nil }
func (e *captureNetEntity) RespondMID(mid uint64, v any) error {
	data, err := message.Serialize(v)
	if err != nil {
		return err
	}
	e.mu.Lock()
	if e.replies == nil {
		e.replies = make(map[uint64][]byte)
	}
	e.replies[mid] = data
	e.mu.Unlock()
	if e.replyCh != nil {
		e.replyCh <- mid
	}
	return nil
}
func (e *captureNetEntity) Sync(_ int64, _ map[string]any) error {
	e.mu.Lock()
	e.syncCnt++
	e.mu.Unlock()
	return nil
}

func TestOutOfOrderAsyncRespondPreservesExactMID(t *testing.T) {
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	node.handler = h
	defer h.closeSchedulers()

	room := &DedicatedRoomComp{members: make(map[int64]bool)}
	if err := h.register(room, []component.Option{
		component.WithName("droom"),
		component.WithDedicatedScheduler(),
	}); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	ent := &captureNetEntity{replyCh: make(chan uint64, 2)}
	s := session.New(ent)

	slowBytes, _ := message.Serialize(&testdata.Ping{Content: "slow"})
	fastBytes, _ := message.Serialize(&testdata.Ping{Content: "fast"})

	handler := h.localHandlers["droom.AsyncJoin"]
	h.localProcess(handler, 11, s, &message.Message{Type: message.Request, ID: 11, Route: "droom.AsyncJoin", Data: slowBytes})
	h.localProcess(handler, 22, s, &message.Message{Type: message.Request, ID: 22, Route: "droom.AsyncJoin", Data: fastBytes})

	first := <-ent.replyCh
	second := <-ent.replyCh
	if first != 22 || second != 11 {
		t.Logf("reply order: first=%d second=%d (both verified by MID)", first, second)
	}

	var p11, p22 testdata.Pong
	if err := decodeCallReply(ent.replies[11], &p11); err != nil {
		t.Fatal(err)
	}
	if err := decodeCallReply(ent.replies[22], &p22); err != nil {
		t.Fatal(err)
	}
	if p11.Content != "async:slow" || p22.Content != "async:fast" {
		t.Fatalf("cross-wired MIDs: mid11=%q mid22=%q", p11.Content, p22.Content)
	}
}

func TestSessionCloserRunsOnSameDedicatedLane(t *testing.T) {
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	node.handler = h
	defer h.closeSchedulers()

	room := &DedicatedRoomComp{
		members: make(map[int64]bool),
		closed:  make(chan int64, 16),
	}
	if err := h.register(room, []component.Option{
		component.WithName("droom"),
		component.WithDedicatedScheduler(),
	}); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	cancelHook := session.Lifetime.OnClosedCancel(h.dispatchSessionClosed)
	defer cancelHook()

	pingBytes, _ := message.Serialize(&testdata.Ping{Content: "hi"})
	joinHandler := h.localHandlers["droom.Join"]

	// Concurrently fire Join requests and session disconnects to prove race-free same-lane cleanup.
	const total = 10
	sessions := make([]*session.Session, total)
	for i := range total {
		ent := &captureNetEntity{}
		s := session.New(ent)
		sessions[i] = s
		h.localProcess(joinHandler, uint64(i+1), s, &message.Message{
			Type:  message.Request,
			ID:    uint64(i + 1),
			Route: "droom.Join",
			Data:  pingBytes,
		})
	}
	for _, s := range sessions {
		session.Lifetime.Close(s)
	}
	for range total {
		select {
		case <-room.closed:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for OnSessionClosed")
		}
	}

	// Verify map is empty via Count on the same lane.
	var out testdata.Pong
	if err := h.callProcess(context.Background(), sessions[0], "droom.Count", &testdata.Ping{}, &out); err != nil {
		t.Fatalf("Count call failed: %v", err)
	}
	if out.Content != "0" {
		t.Fatalf("remaining members = %q, want \"0\"", out.Content)
	}
}

func TestLocationTransparentCrossLaneAndSameLaneCall(t *testing.T) {
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	node.handler = h
	defer h.closeSchedulers()

	room := &DedicatedRoomComp{members: make(map[int64]bool)}
	wallet := &WalletComp{balances: map[int64]int{7: 100}}
	shop := &ShopComp{}

	if err := h.register(room, []component.Option{
		component.WithName("droom"),
		component.WithDedicatedScheduler(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.register(wallet, []component.Option{
		component.WithName("wallet"),
		component.WithDedicatedScheduler(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.register(shop, []component.Option{
		component.WithName("shop"),
		component.WithUIDScheduler(),
	}); err != nil {
		t.Fatal(err)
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

	// Cross-lane Call: shop (UID keyed lane) -> wallet (dedicated lane).
	var buyResp testdata.Pong
	if err := a.session.Call(context.Background(), "shop.Buy", &testdata.Ping{Content: "sword"}, &buyResp); err != nil {
		t.Fatalf("shop.Buy failed: %v", err)
	}
	if buyResp.Content == "" {
		t.Fatal("expected lane transition trace in response")
	}
	if got := a.session.String("last_deduct"); got != "sword" {
		t.Fatalf("session state not propagated from callee: got %q, want sword", got)
	}

	// Same-lane Call: droom.SelfCall -> droom.Join runs inline without self-deadlock.
	var selfResp testdata.Pong
	if err := a.session.Call(context.Background(), "droom.SelfCall", &testdata.Ping{Content: "inline"}, &selfResp); err != nil {
		t.Fatalf("same-lane SelfCall failed: %v", err)
	}
	if selfResp.Content != "joined:inline" {
		t.Fatalf("selfResp = %q, want joined:inline", selfResp.Content)
	}
}

func TestWithConcurrentRunsInParallel(t *testing.T) {
	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	node.handler = h
	defer h.closeSchedulers()

	comp := &ConcurrentComp{
		entered: make(chan struct{}, 2),
		release: make(chan struct{}),
	}
	if err := h.register(comp, []component.Option{
		component.WithName("stateless"),
		component.WithConcurrent(),
	}); err != nil {
		t.Fatal(err)
	}

	ent := &captureNetEntity{replyCh: make(chan uint64, 2)}
	s := session.New(ent)
	payload, _ := message.Serialize(&testdata.Ping{Content: "p"})
	handler := h.localHandlers["stateless.Barrier"]

	h.localProcess(handler, 1, s, &message.Message{Type: message.Request, ID: 1, Route: "stateless.Barrier", Data: payload})
	h.localProcess(handler, 2, s, &message.Message{Type: message.Request, ID: 2, Route: "stateless.Barrier", Data: payload})

	// Both handlers must enter simultaneously before either is released.
	for range 2 {
		select {
		case <-comp.entered:
		case <-time.After(2 * time.Second):
			t.Fatal("WithConcurrent did not execute both handlers in parallel")
		}
	}
	close(comp.release)

	for range 2 {
		select {
		case <-ent.replyCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for concurrent responses")
		}
	}
}
