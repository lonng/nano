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
	"errors"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/session"
)

func TestGroupAddAndLeave(t *testing.T) {
	g := NewGroup("test_add")

	const workers = 100
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(id int) {
			defer wg.Done()
			s := session.New(nil)
			if err := s.Bind(int64(id + 1)); err != nil {
				t.Errorf("bind failed: %v", err)
				return
			}
			if err := g.Add(s); err != nil {
				t.Errorf("add failed: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if g.Count() != workers {
		t.Fatalf("expected count %d, got %d", workers, g.Count())
	}

	target := rand.Int64N(workers) + 1
	if !g.Contains(target) {
		t.Fatalf("expected group to contain uid %d", target)
	}

	found, err := g.FindMember(func(s *session.Session) bool {
		return s.UID() == target
	})
	if err != nil || found.UID() != target {
		t.Fatalf("FindMember(%d) = (%v, %v), want uid %d", target, found, err, target)
	}

	if err := g.LeaveAll(); err != nil {
		t.Fatalf("LeaveAll failed: %v", err)
	}
	if g.Count() != 0 {
		t.Fatalf("expected empty group, got %d", g.Count())
	}
}

func TestGroupBroadcastMulticastAndClose(t *testing.T) {
	g := NewGroup("room")

	e1 := nanotest.NewNetworkEntity()
	s1 := session.New(e1)
	if err := s1.Bind(1); err != nil {
		t.Fatal(err)
	}

	e2 := nanotest.NewNetworkEntity()
	s2 := session.New(e2)
	if err := s2.Bind(2); err != nil {
		t.Fatal(err)
	}

	if err := g.Add(s1); err != nil {
		t.Fatal(err)
	}
	if err := g.Add(s1); !errors.Is(err, ErrSessionDuplication) {
		t.Fatalf("expected ErrSessionDuplication, got %v", err)
	}
	if err := g.Add(s2); err != nil {
		t.Fatal(err)
	}

	if err := g.Broadcast("onChat", []byte("hello")); err != nil {
		t.Fatalf("Broadcast failed: %v", err)
	}
	if got := e1.FindResponseByRoute("onChat"); string(got.([]byte)) != "hello" {
		t.Fatalf("unexpected broadcast payload for s1: %v", got)
	}
	if got := e2.FindResponseByRoute("onChat"); string(got.([]byte)) != "hello" {
		t.Fatalf("unexpected broadcast payload for s2: %v", got)
	}

	if err := g.Multicast("onNotice", []byte("only-2"), func(s *session.Session) bool {
		return s.UID() == 2
	}); err != nil {
		t.Fatalf("Multicast failed: %v", err)
	}
	if got := e1.FindResponseByRoute("onNotice"); got != nil {
		t.Fatalf("expected s1 to be filtered out, got %v", got)
	}
	if got := e2.FindResponseByRoute("onNotice"); string(got.([]byte)) != "only-2" {
		t.Fatalf("unexpected multicast payload for s2: %v", got)
	}

	if err := g.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if err := g.Close(); !errors.Is(err, ErrGroupClosed) {
		t.Fatalf("expected ErrGroupClosed, got %v", err)
	}
	if err := g.Add(s1); !errors.Is(err, ErrGroupClosed) {
		t.Fatalf("expected ErrGroupClosed on Add, got %v", err)
	}
	if err := g.Broadcast("onChat", []byte("closed")); !errors.Is(err, ErrGroupClosed) {
		t.Fatalf("expected ErrGroupClosed on Broadcast, got %v", err)
	}
}

type batchMockEntity struct {
	*nanotest.NetworkEntity
	gateKey string
	sink    *batchCallRecorder
}

type batchCallRecorder struct {
	calls map[string][][]int64
}

func (b *batchMockEntity) BatchKey() string { return b.gateKey }

func (b *batchMockEntity) BatchPush(sessionIDs []int64, _ string, _ []byte) error {
	b.sink.calls[b.gateKey] = append(b.sink.calls[b.gateKey], sessionIDs)
	return nil
}

func TestGroupBroadcastCoalescesPerGateBatchPush(t *testing.T) {
	rec := &batchCallRecorder{calls: make(map[string][][]int64)}
	g := NewGroup("cluster-room")

	// Three sessions across two gates plus one local session.
	s1 := session.NewWithID(1, &batchMockEntity{NetworkEntity: nanotest.NewNetworkEntity(), gateKey: "gate-a", sink: rec})
	s2 := session.NewWithID(2, &batchMockEntity{NetworkEntity: nanotest.NewNetworkEntity(), gateKey: "gate-a", sink: rec})
	s3 := session.NewWithID(3, &batchMockEntity{NetworkEntity: nanotest.NewNetworkEntity(), gateKey: "gate-b", sink: rec})
	localEnt := nanotest.NewNetworkEntity()
	sLocal := session.NewWithID(4, localEnt)

	for _, s := range []*session.Session{s1, s2, s3, sLocal} {
		if err := g.Add(s); err != nil {
			t.Fatal(err)
		}
	}

	if err := g.Broadcast("onTick", []byte("state")); err != nil {
		t.Fatalf("Broadcast failed: %v", err)
	}

	if len(rec.calls["gate-a"]) != 1 || len(rec.calls["gate-a"][0]) != 2 {
		t.Fatalf("expected 1 coalesced batch push for gate-a with 2 sessions, got %+v", rec.calls["gate-a"])
	}
	if len(rec.calls["gate-b"]) != 1 || len(rec.calls["gate-b"][0]) != 1 {
		t.Fatalf("expected 1 coalesced batch push for gate-b with 1 session, got %+v", rec.calls["gate-b"])
	}
	if got := localEnt.FindResponseByRoute("onTick"); string(got.([]byte)) != "state" {
		t.Fatalf("expected local session to receive direct push, got %v", got)
	}
}
