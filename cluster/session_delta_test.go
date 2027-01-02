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
	"fmt"
	"sync"
	"testing"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

type loopbackSyncClient struct {
	clusterpb.MemberClient
	edge      *Node
	loseReply bool
}

func (c *loopbackSyncClient) SyncSession(ctx context.Context, req *clusterpb.SyncSessionRequest, _ ...grpc.CallOption) (*clusterpb.SyncSessionResponse, error) {
	resp, err := c.edge.SyncSession(ctx, req)
	if c.loseReply {
		return nil, errors.New("lost reply")
	}
	return resp, err
}

func newSyncPair() (*session.Session, *loopbackSyncClient) {
	edge := session.NewWithID(42, nil)
	node := &Node{sessions: map[int64]*session.Session{42: edge}}
	return edge, &loopbackSyncClient{edge: node}
}

func domainMirror(client clusterpb.MemberClient) *session.Session {
	a := &acceptor{sid: 42, edgeClient: client}
	a.session = session.NewWithID(42, a)
	return a.session
}

func syncMirror(t *testing.T, s *session.Session) {
	t.Helper()
	if err := s.SyncIfDirty(); err != nil {
		t.Fatal(err)
	}
}

func TestDomainSyncKeepsUnrelatedKeys(t *testing.T) {
	edge, client := newSyncPair()
	edge.Set("login", "edge")
	first := domainMirror(client)
	first.Set("room", "old")
	syncMirror(t, first)
	second := domainMirror(client)
	second.Set("room", "new")
	syncMirror(t, second)
	first.Set("rank", nil)
	syncMirror(t, first)
	if edge.String("login") != "edge" || edge.String("room") != "new" || !edge.Has("rank") || edge.Value("rank") != nil {
		t.Fatalf("stale mirror replaced unrelated state: %v", edge.State())
	}
	// A restarted Domain has no old keys to delete.
	restarted := domainMirror(client)
	restarted.Set("mw", true)
	syncMirror(t, restarted)
	restarted.Clear()
	syncMirror(t, restarted)
	if edge.Has("mw") || !edge.Has("rank") || edge.String("room") != "new" {
		t.Fatalf("clear escaped the fresh mirror: %v", edge.State())
	}
}

func TestDomainSyncDeletesLastKey(t *testing.T) {
	edge, client := newSyncPair()
	s := domainMirror(client)
	s.Set("only", 1)
	syncMirror(t, s)
	s.Delete("only")
	syncMirror(t, s)
	if edge.Has("only") {
		t.Fatal("deleted final key still present on Edge")
	}
}

func TestDomainSyncLostReply(t *testing.T) {
	edge, client := newSyncPair()
	s := domainMirror(client)
	s.Set("state", "original")
	syncMirror(t, s)
	client.loseReply = true
	s.Set("state", "temporary")
	s.Set("temp", 1)
	if err := s.SyncIfDirty(); err == nil {
		t.Fatal("expected lost reply")
	}
	client.loseReply = false
	s.Restore(map[string]any{"state": "original"})
	syncMirror(t, s)
	if edge.Has("temp") || edge.String("state") != "original" {
		t.Fatalf("retry left stale data: %v", edge.State())
	}
}

func TestDomainSyncConcurrentKeys(t *testing.T) {
	edge, client := newSyncPair()
	var group sync.WaitGroup
	for _, key := range []string{"chat", "game", "lobby"} {
		group.Go(func() {
			s := domainMirror(client)
			for i := range 20 {
				s.Set(key, i)
				if err := s.Sync(); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	group.Wait()
	for _, key := range []string{"chat", "game", "lobby"} {
		if edge.Float64(key) != 19 {
			t.Fatalf("lost %s: %v", key, edge.State())
		}
	}
}

func BenchmarkDomainSyncOneKey(b *testing.B) {
	for _, size := range []int{1, 64} {
		b.Run(fmt.Sprintf("keys=%d", size), func(b *testing.B) {
			_, client := newSyncPair()
			s := domainMirror(client)
			for i := 1; i < size; i++ {
				s.Set(fmt.Sprint(i), "original")
			}
			n := 0
			for b.Loop() {
				n++
				s.Set("counter", n)
				if err := s.Sync(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestDomainSyncRejectsMalformedStateBeforeBind(t *testing.T) {
	edge, client := newSyncPair()
	edge.Set("keep", true)
	for _, req := range []*clusterpb.SyncSessionRequest{
		{State: []byte("{")},
		{State: []byte("{}"), DeletedKeys: []string{"keep"}},
		{Upserts: map[string][]byte{"key": nil}},
		{Upserts: map[string][]byte{"key": []byte("["), "other": []byte("true")}, DeletedKeys: []string{"keep"}},
		{Upserts: map[string][]byte{"keep": []byte("false")}, DeletedKeys: []string{"keep"}},
	} {
		req.SessionId, req.Uid = edge.ID(), 123
		if _, err := client.edge.SyncSession(t.Context(), req); err == nil {
			t.Fatalf("accepted invalid request: %v", req)
		}
		if edge.UID() != 0 || edge.Value("keep") != true || edge.Has("other") {
			t.Fatalf("partially applied invalid request: %v", req)
		}
	}
}

func TestDomainSyncLegacyPeer(t *testing.T) {
	edge, client := newSyncPair()
	edge.Set("old", 1)
	if _, err := client.edge.SyncSession(t.Context(), &clusterpb.SyncSessionRequest{
		SessionId: edge.ID(), State: []byte(`{"new":true}`),
	}); err != nil {
		t.Fatal(err)
	}
	if edge.Has("old") || edge.Value("new") != true {
		t.Fatal("legacy snapshot no longer replaces state")
	}
	old := &stubSyncMemberClient{legacy: true}
	s := domainMirror(old)
	s.Set("room", "one")
	if err := s.Sync(); err == nil || len(old.lastSyncReq.State) > 0 {
		t.Fatal("legacy Edge silently accepted or restored a partial patch")
	}
	old.legacy = false
	old.lastSyncReq = nil
	syncMirror(t, s)
	if old.lastSyncReq == nil || len(old.lastSyncReq.Upserts) == 0 {
		t.Fatal("missing retry after upgrading Edge")
	}
}

func TestDomainSyncNestedValues(t *testing.T) {
	edge, client := newSyncPair()
	s := domainMirror(client)
	value := map[string]string{"key": "first"}
	s.Set("nested", value)
	syncMirror(t, s)
	value["key"] = "second"
	s.Set("nested", value)
	syncMirror(t, s)
	if edge.Value("nested").(map[string]any)["key"] != "second" {
		t.Fatal("lost in-place update")
	}
}

type pausedSyncClient struct {
	*loopbackSyncClient
	entered chan struct{}
	resume  chan struct{}
}

func (c *pausedSyncClient) SyncSession(ctx context.Context, req *clusterpb.SyncSessionRequest, opts ...grpc.CallOption) (*clusterpb.SyncSessionResponse, error) {
	c.entered <- struct{}{}
	<-c.resume
	return c.loopbackSyncClient.SyncSession(ctx, req, opts...)
}

func TestDomainSyncOverlap(t *testing.T) {
	edge, client := newSyncPair()
	paused := &pausedSyncClient{loopbackSyncClient: client, entered: make(chan struct{}, 1), resume: make(chan struct{})}
	s := domainMirror(paused)
	s.Set("room", "one")
	done := make(chan error, 1)
	go func() { done <- s.Sync() }()
	<-paused.entered
	s.Set("room", "two")
	err := s.Sync()
	close(paused.resume)
	if err == nil {
		t.Fatal("overlapping sync should return an error")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	if edge.String("room") != "two" {
		t.Fatal("explicit retry lost the newer value")
	}
}

func TestDomainSyncOnlySendsChangedKeys(t *testing.T) {
	stub := &stubSyncMemberClient{}
	s := domainMirror(stub)
	s.Set("edge", 1)
	s.Set("delete", 1)
	syncMirror(t, s)
	s.Set("new", nil)
	s.Delete("delete")
	syncMirror(t, s)
	req := stub.lastSyncReq
	if len(req.State) != 0 || len(req.Upserts) != 1 || string(req.Upserts["new"]) != "null" || len(req.DeletedKeys) != 1 || req.DeletedKeys[0] != "delete" {
		t.Fatalf("unexpected patch: %v", req)
	}
	stub.lastSyncReq = nil
	syncMirror(t, s)
	if stub.lastSyncReq != nil {
		t.Fatal("clean mirror sent a redundant RPC")
	}
}
