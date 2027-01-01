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
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/internal/codec"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

func readAllPackets(t *testing.T, conn net.Conn) []*packet.Packet {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	raw, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("failed to read from client pipe: %v", err)
	}
	dec := codec.NewDecoder()
	pkts, err := dec.Decode(raw)
	if err != nil {
		t.Fatalf("failed to decode packets: %v", err)
	}
	return pkts
}

func TestAgentKickWithReason(t *testing.T) {
	node := &Node{
		sessions: make(map[int64]*session.Session),
	}
	h := NewHandler(node, nil)

	clientConn, serverConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()

	done := make(chan struct{})
	go func() {
		h.handle(serverConn)
		close(done)
	}()

	sid, s := waitForSingleSession(t, node)

	pktsCh := make(chan []*packet.Packet, 1)
	go func() {
		pktsCh <- readAllPackets(t, clientConn)
	}()

	if err := s.Kick("duplicate login"); err != nil {
		t.Fatalf("Kick failed: %v", err)
	}

	// Subsequent Kick must be idempotent and report already closed.
	if err := s.Kick("again"); !errors.Is(err, ErrCloseClosedSession) {
		t.Fatalf("expected ErrCloseClosedSession on second Kick, got %v", err)
	}

	select {
	case pkts := <-pktsCh:
		if len(pkts) != 1 {
			t.Fatalf("expected 1 kick packet, got %d", len(pkts))
		}
		if pkts[0].Type != packet.Kick {
			t.Fatalf("packet type = %d, want %d (Kick)", pkts[0].Type, packet.Kick)
		}
		var payload kickPayload
		if err := json.Unmarshal(pkts[0].Data, &payload); err != nil {
			t.Fatalf("unmarshal kick payload failed: %v", err)
		}
		if payload.Reason != "duplicate login" {
			t.Fatalf("kick reason = %q, want %q", payload.Reason, "duplicate login")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for kick packet on client side")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handle goroutine to exit after Kick")
	}

	if node.findSession(sid) != nil {
		t.Fatalf("expected session %d to be removed from node", sid)
	}
}

func TestAgentKickEmptyReason(t *testing.T) {
	node := &Node{
		sessions: make(map[int64]*session.Session),
	}
	h := NewHandler(node, nil)

	clientConn, serverConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()

	done := make(chan struct{})
	go func() {
		h.handle(serverConn)
		close(done)
	}()

	_, s := waitForSingleSession(t, node)

	pktsCh := make(chan []*packet.Packet, 1)
	go func() {
		pktsCh <- readAllPackets(t, clientConn)
	}()

	if err := s.Kick(""); err != nil {
		t.Fatalf("Kick failed: %v", err)
	}

	select {
	case pkts := <-pktsCh:
		if len(pkts) != 1 || pkts[0].Type != packet.Kick {
			t.Fatalf("expected single Kick packet, got %+v", pkts)
		}
		if len(pkts[0].Data) != 0 {
			t.Fatalf("expected empty payload for empty reason, got %q", string(pkts[0].Data))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for kick packet")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handle exit")
	}
}

func TestCloseSessionRPCWithKick(t *testing.T) {
	node := &Node{
		sessions: make(map[int64]*session.Session),
	}
	h := NewHandler(node, nil)

	clientConn, serverConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()

	done := make(chan struct{})
	go func() {
		h.handle(serverConn)
		close(done)
	}()

	sid, _ := waitForSingleSession(t, node)

	pktsCh := make(chan []*packet.Packet, 1)
	go func() {
		pktsCh <- readAllPackets(t, clientConn)
	}()

	if _, err := node.CloseSession(context.Background(), &clusterpb.CloseSessionRequest{
		SessionId: sid,
		Reason:    "server maintenance",
		Kick:      true,
	}); err != nil {
		t.Fatalf("CloseSession RPC failed: %v", err)
	}

	select {
	case pkts := <-pktsCh:
		if len(pkts) != 1 || pkts[0].Type != packet.Kick {
			t.Fatalf("expected single Kick packet, got %+v", pkts)
		}
		var payload kickPayload
		if err := json.Unmarshal(pkts[0].Data, &payload); err != nil {
			t.Fatalf("unmarshal kick payload failed: %v", err)
		}
		if payload.Reason != "server maintenance" {
			t.Fatalf("kick reason = %q, want %q", payload.Reason, "server maintenance")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for kick packet from CloseSession RPC")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handle exit")
	}
}

type stubMemberClient struct {
	clusterpb.MemberClient
	lastCloseReq *clusterpb.CloseSessionRequest
}

func (s *stubMemberClient) CloseSession(_ context.Context, in *clusterpb.CloseSessionRequest, _ ...grpc.CallOption) (*clusterpb.CloseSessionResponse, error) {
	s.lastCloseReq = in
	return &clusterpb.CloseSessionResponse{}, nil
}

func TestAcceptorKickForwardsToGate(t *testing.T) {
	stub := &stubMemberClient{}
	ac := &acceptor{
		sid:        9876,
		gateClient: stub,
	}
	s := session.New(ac)

	if err := s.Kick("banned"); err != nil {
		t.Fatalf("acceptor Kick failed: %v", err)
	}
	if stub.lastCloseReq == nil {
		t.Fatal("expected CloseSession RPC to be invoked")
	}
	if stub.lastCloseReq.SessionId != 9876 || !stub.lastCloseReq.Kick || stub.lastCloseReq.Reason != "banned" {
		t.Fatalf("unexpected CloseSessionRequest: %+v", stub.lastCloseReq)
	}
}
