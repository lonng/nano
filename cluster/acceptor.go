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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync/atomic"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/session"
)

type remoteAddr string

func (r remoteAddr) Network() string { return "tcp" }
func (r remoteAddr) String() string  { return string(r) }

// acceptor implements session.NetworkEntity, session.Kicker, session.Syncer,
// session.BatchPusher, and session.Caller on domain nodes, forwarding pushes,
// responses, close/kick requests, session sync, and RPC calls over gRPC.
type acceptor struct {
	sid         int64
	edgeClient  clusterpb.MemberClient
	session     *session.Session
	rpcHandler  rpcHandler
	callHandler callHandler
	edgeAddr    string
	remoteAddr  string

	// Only the active Sync accesses acknowledged. A nil entry marks a key
	// whose previous RPC may have applied even though its reply was lost.
	syncing      atomic.Bool
	acknowledged map[string][]byte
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
	_, err = a.edgeClient.HandlePush(ctx, request)
	return err
}

// BatchKey implements session.BatchPusher by identifying the originating edge
// address shared by sessions routed through the same edge node.
func (a *acceptor) BatchKey() string {
	return a.edgeAddr
}

// BatchPush implements session.BatchPusher by delivering a single gRPC batch
// push to the originating edge node for all specified sessionIDs.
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
	_, err := a.edgeClient.HandleBatchPush(ctx, request)
	return err
}

// Notify implements session.NetworkEntity.
func (a *acceptor) Notify(route string, v any) error {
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

// RespondMID implements session.NetworkEntity.
func (a *acceptor) RespondMID(mid uint64, v any) error {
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
	_, err = a.edgeClient.HandleResponse(ctx, request)
	return err
}

// Close implements session.NetworkEntity.
func (a *acceptor) Close() error {
	request := &clusterpb.CloseSessionRequest{
		SessionId: a.sid,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err := a.edgeClient.CloseSession(ctx, request)
	return err
}

// Kick implements session.Kicker by requesting the originating edge node to
// send a protocol-level kick notification before closing the client session.
func (a *acceptor) Kick(reason string) error {
	request := &clusterpb.CloseSessionRequest{
		SessionId: a.sid,
		Reason:    reason,
		Kick:      true,
	}
	ctx, cancel := rpcContext()
	defer cancel()
	_, err := a.edgeClient.CloseSession(ctx, request)
	return err
}

// Sync sends the changes since this Domain mirror's last acknowledged sync.
// Never send a partial mirror as a legacy snapshot: an older Edge would
// replace the entire store. No session lock is held across the RPC.
func (a *acceptor) Sync(uid int64, data map[string]any) error {
	if !a.syncing.CompareAndSwap(false, true) {
		return errors.New("cluster: session sync already in progress")
	}
	defer a.syncing.Store(false)

	// Keep immutable JSON values rather than shallow copies of maps or slices.
	changes := make(map[string][]byte)
	for key, value := range data {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if !bytes.Equal(raw, a.acknowledged[key]) {
			changes[key] = raw
		}
	}
	req := &clusterpb.SyncSessionRequest{SessionId: a.sid, Uid: uid, Upserts: changes}
	for key := range a.acknowledged {
		if _, exists := data[key]; !exists {
			req.DeletedKeys = append(req.DeletedKeys, key)
		}
	}
	ctx, cancel := rpcContext()
	defer cancel()
	resp, err := a.edgeClient.SyncSession(ctx, req)
	if len(changes) == 0 && len(req.DeletedKeys) == 0 {
		return err
	}
	if a.acknowledged == nil {
		a.acknowledged = make(map[string][]byte)
	}
	if err == nil && !resp.GetDeltaApplied() {
		err = errors.New("cluster: Edge does not support session deltas; upgrade Edge before Domain")
	}
	if err != nil {
		// Retry even if the caller restores the old value or removes a newly
		// introduced key before the next attempt.
		for key := range changes {
			a.acknowledged[key] = nil
		}
		for _, key := range req.DeletedKeys {
			a.acknowledged[key] = nil
		}
		return err
	}
	for key, raw := range changes {
		a.acknowledged[key] = raw
	}
	for _, key := range req.DeletedKeys {
		delete(a.acknowledged, key)
	}
	return nil
}

// RemoteAddr implements session.NetworkEntity. It returns the client's remote
// address forwarded by the edge node, or a placeholder address if unavailable.
func (a *acceptor) RemoteAddr() net.Addr {
	if a.remoteAddr != "" {
		return remoteAddr(a.remoteAddr)
	}
	return remoteAddr("unknown")
}
