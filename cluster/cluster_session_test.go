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
	"encoding/json"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

type stubSyncMemberClient struct {
	clusterpb.MemberClient
	lastSyncReq *clusterpb.SyncSessionRequest
	legacy      bool
}

func (s *stubSyncMemberClient) SyncSession(_ context.Context, in *clusterpb.SyncSessionRequest, _ ...grpc.CallOption) (*clusterpb.SyncSessionResponse, error) {
	s.lastSyncReq = in
	return &clusterpb.SyncSessionResponse{DeltaApplied: !s.legacy}, nil
}

func TestBackendSessionMirrorsGateIDUIDAndRemoteAddr(t *testing.T) {
	node := &Node{
		sessions:  make(map[int64]*session.Session),
		rpcClient: newRPCClient(),
	}
	node.handler = NewHandler(node, nil)
	defer node.rpcClient.closePool()

	const gateSID int64 = 90001
	const uid int64 = 4242
	const clientIP = "203.0.113.7:54321"

	s, err := node.findOrCreateSession(gateSID, "127.0.0.1:19999", uid, clientIP)
	if err != nil {
		t.Fatalf("findOrCreateSession failed: %v", err)
	}
	if s.ID() != gateSID {
		t.Fatalf("backend session ID = %d, want %d", s.ID(), gateSID)
	}
	if s.UID() != uid {
		t.Fatalf("backend session UID = %d, want %d", s.UID(), uid)
	}
	if got := s.RemoteAddr().String(); got != clientIP {
		t.Fatalf("backend session RemoteAddr = %q, want %q", got, clientIP)
	}

	// Subsequent lookup with an updated UID updates the cached session in place.
	s2, err := node.findOrCreateSession(gateSID, "127.0.0.1:19999", 8888, clientIP)
	if err != nil {
		t.Fatalf("second findOrCreateSession failed: %v", err)
	}
	if s2 != s {
		t.Fatal("expected cached backend session to be reused")
	}
	if s2.UID() != 8888 {
		t.Fatalf("updated UID = %d, want 8888", s2.UID())
	}
}

func TestAcceptorSyncAndGateSyncSessionRPC(t *testing.T) {
	stub := &stubSyncMemberClient{}
	ac := &acceptor{
		sid:        5555,
		edgeClient: stub,
		remoteAddr: "198.51.100.10:1234",
	}
	backendSession := session.NewWithID(5555, ac)
	if err := backendSession.Bind(1001); err != nil {
		t.Fatal(err)
	}
	backendSession.Set("guild", "dragons")

	if err := backendSession.Sync(); err != nil {
		t.Fatalf("backendSession.Sync failed: %v", err)
	}
	if stub.lastSyncReq == nil {
		t.Fatal("expected SyncSession RPC to be invoked")
	}
	if stub.lastSyncReq.SessionId != 5555 || stub.lastSyncReq.Uid != 1001 {
		t.Fatalf("unexpected SyncSessionRequest: %+v", stub.lastSyncReq)
	}

	// Apply the same request onto a gate Node and verify state restoration.
	gateNode := &Node{
		sessions: make(map[int64]*session.Session),
	}
	gateSession := session.NewWithID(5555, nil)
	gateNode.storeSession(gateSession)

	if _, err := gateNode.SyncSession(context.Background(), stub.lastSyncReq); err != nil {
		t.Fatalf("gateNode.SyncSession failed: %v", err)
	}
	if gateSession.UID() != 1001 {
		t.Fatalf("gateSession.UID() = %d, want 1001", gateSession.UID())
	}
	if gateSession.String("guild") != "dragons" {
		t.Fatalf("gateSession guild = %q, want dragons", gateSession.String("guild"))
	}

	// Legacy Domain snapshots still replace the complete state.
	raw, _ := json.Marshal(map[string]any{"level": float64(10)})
	if _, err := gateNode.SyncSession(context.Background(), &clusterpb.SyncSessionRequest{
		SessionId: 5555,
		State:     raw,
	}); err != nil {
		t.Fatalf("second SyncSession failed: %v", err)
	}
	if gateSession.Float64("level") != 10 {
		t.Fatalf("gateSession level = %v, want 10", gateSession.Float64("level"))
	}
}

func TestDelMemberInvalidatesStickyRouterBindings(t *testing.T) {
	node := &Node{
		sessions: make(map[int64]*session.Session),
	}
	node.handler = NewHandler(node, nil)
	node.cluster = newCluster(node)
	defer node.cluster.stop()

	s1 := session.New(nil)
	s1.Router().Bind("room", "127.0.0.1:4001")
	s1.Router().Bind("chat", "127.0.0.1:4002")
	node.storeSession(s1)

	s2 := session.New(nil)
	s2.Router().Bind("room", "127.0.0.1:4001")
	node.storeSession(s2)

	if _, err := node.DelMember(context.Background(), &clusterpb.DelMemberRequest{
		ServiceAddr: "127.0.0.1:4001",
	}); err != nil {
		t.Fatalf("DelMember failed: %v", err)
	}

	if _, found := s1.Router().Find("room"); found {
		t.Fatal("expected s1 room sticky route to be invalidated")
	}
	if _, found := s2.Router().Find("room"); found {
		t.Fatal("expected s2 room sticky route to be invalidated")
	}
	if addr, found := s1.Router().Find("chat"); !found || addr != "127.0.0.1:4002" {
		t.Fatalf("expected s1 chat route preserved, got (%q, %v)", addr, found)
	}
}

func TestRPCContextHonorsTimeout(t *testing.T) {
	prev := env.RPCTimeout
	t.Cleanup(func() { env.RPCTimeout = prev })

	env.RPCTimeout = 2 * time.Second
	ctx, cancel := rpcContext()
	defer cancel()
	if _, ok := ctx.Deadline(); !ok {
		t.Fatal("expected deadline when env.RPCTimeout > 0")
	}

	env.RPCTimeout = 0
	ctxNoDeadline, cancelNoDeadline := rpcContext()
	defer cancelNoDeadline()
	if _, ok := ctxNoDeadline.Deadline(); ok {
		t.Fatal("expected no deadline when env.RPCTimeout <= 0")
	}
}
