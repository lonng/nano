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
	"net"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/mock"
	"github.com/nano-ecosystem/nano/session"
)

type remoteAddr string

func (r remoteAddr) Network() string { return "tcp" }
func (r remoteAddr) String() string  { return string(r) }

// acceptor implements session.NetworkEntity, session.Kicker, session.Syncer,
// session.BatchPusher, and session.Caller on backend nodes, forwarding pushes,
// responses, close/kick requests, session sync, and RPC calls over gRPC.
type acceptor struct {
	sid         int64
	gateClient  clusterpb.MemberClient
	session     *session.Session
	lastMid     uint64
	rpcHandler  rpcHandler
	callHandler callHandler
	gateAddr    string
	remoteAddr  string
}

// Push implements session.NetworkEntity.
func (a *acceptor) Push(route string, v any) error {
	data, err := message.Serialize(v)
	if err != nil {
		return err
	}
	request := &clusterpb.PushMessage{
		SessionId: a.sid,
		Route:     route,
		Data:      data,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err = a.gateClient.HandlePush(ctx, request)
	return err
}

// BatchKey implements session.BatchPusher by identifying the originating gate
// address shared by sessions routed through the same gate node.
func (a *acceptor) BatchKey() string {
	return a.gateAddr
}

// BatchPush implements session.BatchPusher by delivering a single gRPC batch
// push to the originating gate node for all specified sessionIDs.
func (a *acceptor) BatchPush(sessionIDs []int64, route string, data []byte) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	request := &clusterpb.BatchPushMessage{
		SessionIds: sessionIDs,
		Route:      route,
		Data:       data,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err := a.gateClient.HandleBatchPush(ctx, request)
	return err
}

// RPC implements session.NetworkEntity.
func (a *acceptor) RPC(route string, v any) error {
	data, err := message.Serialize(v)
	if err != nil {
		return err
	}
	msg := &message.Message{
		Type:  message.Notify,
		Route: route,
		Data:  data,
	}
	if a.rpcHandler == nil {
		return ErrBrokenPipe
	}
	return a.rpcHandler(a.session, msg, true)
}

// Call implements session.Caller for synchronous session-scoped RPC calls.
func (a *acceptor) Call(ctx context.Context, route string, req, resp any) error {
	if a.callHandler == nil {
		return session.ErrCallUnsupported
	}
	return a.callHandler(ctx, a.session, route, req, resp)
}

// LastMid implements session.NetworkEntity.
func (a *acceptor) LastMid() uint64 {
	return a.lastMid
}

// Response implements session.NetworkEntity.
func (a *acceptor) Response(v any) error {
	return a.ResponseMid(a.lastMid, v)
}

// ResponseMid implements session.NetworkEntity.
func (a *acceptor) ResponseMid(mid uint64, v any) error {
	data, err := message.Serialize(v)
	if err != nil {
		return err
	}
	request := &clusterpb.ResponseMessage{
		SessionId: a.sid,
		Id:        mid,
		Data:      data,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err = a.gateClient.HandleResponse(ctx, request)
	return err
}

// Close implements session.NetworkEntity.
func (a *acceptor) Close() error {
	request := &clusterpb.CloseSessionRequest{
		SessionId: a.sid,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err := a.gateClient.CloseSession(ctx, request)
	return err
}

// Kick implements session.Kicker by requesting the originating gate node to
// send a protocol-level kick notification before closing the client session.
func (a *acceptor) Kick(reason string) error {
	request := &clusterpb.CloseSessionRequest{
		SessionId: a.sid,
		Reason:    reason,
		Kick:      true,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err := a.gateClient.CloseSession(ctx, request)
	return err
}

// Sync implements session.Syncer by pushing the session's bound UID and
// JSON-encoded key-value state back to the originating gate node.
func (a *acceptor) Sync(uid int64, data map[string]any) error {
	var stateBytes []byte
	if len(data) > 0 {
		var err error
		stateBytes, err = json.Marshal(data)
		if err != nil {
			return err
		}
	}
	request := &clusterpb.SyncSessionRequest{
		SessionId: a.sid,
		Uid:       uid,
		State:     stateBytes,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err := a.gateClient.SyncSession(ctx, request)
	return err
}

// RemoteAddr implements session.NetworkEntity. It returns the client's remote
// address forwarded by the gate node, or mock.NetAddr if unavailable.
func (a *acceptor) RemoteAddr() net.Addr {
	if a.remoteAddr != "" {
		return remoteAddr(a.remoteAddr)
	}
	return mock.NetAddr{}
}
