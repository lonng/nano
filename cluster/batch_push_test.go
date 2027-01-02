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
	"time"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

type stubBatchMemberClient struct {
	clusterpb.MemberClient
	calls []*clusterpb.BatchPushMessage
}

func (s *stubBatchMemberClient) HandleBatchPush(_ context.Context, in *clusterpb.BatchPushMessage, _ ...grpc.CallOption) (*clusterpb.BatchPushResponse, error) {
	s.calls = append(s.calls, in)
	return &clusterpb.BatchPushResponse{}, nil
}

func TestAcceptorBatchPushAndGateHandleBatchPush(t *testing.T) {
	stub := &stubBatchMemberClient{}
	ac := &acceptor{
		sid:        101,
		edgeAddr:   "127.0.0.1:5000",
		edgeClient: stub,
	}
	if ac.BatchKey() != "127.0.0.1:5000" {
		t.Fatalf("BatchKey() = %q, want 127.0.0.1:5000", ac.BatchKey())
	}
	if err := ac.BatchPush([]int64{101, 102, 103}, "room.msg", []byte("hi")); err != nil {
		t.Fatalf("BatchPush failed: %v", err)
	}
	if len(stub.calls) != 1 || len(stub.calls[0].SessionIds) != 3 {
		t.Fatalf("expected 1 batch push with 3 sessions, got %+v", stub.calls)
	}

	// Gate fans out the batch push to local sessions and reports missing SIDs.
	gateNode := &Node{
		sessions: make(map[int64]*session.Session),
	}
	e1 := nanotest.NewNetworkEntity()
	e2 := nanotest.NewNetworkEntity()
	gateNode.storeSession(session.NewWithID(101, e1))
	gateNode.storeSession(session.NewWithID(102, e2))

	resp, err := gateNode.HandleBatchPush(context.Background(), stub.calls[0])
	if err != nil {
		t.Fatalf("HandleBatchPush failed: %v", err)
	}
	if len(resp.FailedSessionIds) != 1 || resp.FailedSessionIds[0] != 103 {
		t.Fatalf("FailedSessionIds = %v, want [103]", resp.FailedSessionIds)
	}
	if string(e1.FindResponseByRoute("room.msg").([]byte)) != "hi" {
		t.Fatalf("session 101 did not receive expected push")
	}
	if string(e2.FindResponseByRoute("room.msg").([]byte)) != "hi" {
		t.Fatalf("session 102 did not receive expected push")
	}
}

func TestAgentWriteCoalescing(t *testing.T) {
	prevFlush := env.WriteFlushInterval
	t.Cleanup(func() { env.WriteFlushInterval = prevFlush })
	env.WriteFlushInterval = 25 * time.Millisecond

	clientConn, serverConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()

	a := newAgent(serverConn, nil, nil, nil)
	go a.write(nil)
	defer func() { _ = a.Close() }()

	if err := a.Push("ev1", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := a.Push("ev2", []byte("two")); err != nil {
		t.Fatal(err)
	}

	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1024)
	n, err := clientConn.Read(buf)
	if err != nil {
		t.Fatalf("failed to read coalesced packets: %v", err)
	}

	pkts, err := framing.NewDecoder().Decode(buf[:n])
	if err != nil {
		t.Fatalf("failed to decode coalesced packets: %v", err)
	}
	if len(pkts) != 2 {
		t.Fatalf("expected 2 coalesced packets in single read, got %d", len(pkts))
	}
	for i, wantRoute := range []string{"ev1", "ev2"} {
		if pkts[i].Type != packet.Data {
			t.Fatalf("pkt[%d] type = %d, want Data", i, pkts[i].Type)
		}
		m, err := message.Decode(pkts[i].Data)
		if err != nil {
			t.Fatalf("message decode failed: %v", err)
		}
		if m.Route != wantRoute {
			t.Fatalf("pkt[%d] route = %q, want %q", i, m.Route, wantRoute)
		}
	}
}
