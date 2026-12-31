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

// Package mock provides in-memory test doubles for Nano network interfaces.
package mock

import (
	"fmt"
	"net"
)

// NetAddr is a mock implementation of net.Addr.
type NetAddr struct{}

// Network implements net.Addr.
func (a NetAddr) Network() string { return "mock" }

// String implements net.Addr.
func (a NetAddr) String() string { return "mock-addr" }

type message struct {
	route string
	data  any
}

// NetworkEntity is an in-memory mock implementation of session.NetworkEntity
// for unit testing components and handlers without opening network sockets.
type NetworkEntity struct {
	messages   []message
	responses  []any
	msgmap     map[uint64]any
	rpcCall    []message
	closed     bool
	kicked     bool
	kickReason string
}

// NewNetworkEntity returns a new initialized mock NetworkEntity.
func NewNetworkEntity() *NetworkEntity {
	return &NetworkEntity{
		msgmap: make(map[uint64]any),
	}
}

// RPC records an outbound RPC call on route with payload v.
func (n *NetworkEntity) RPC(route string, v any) error {
	n.rpcCall = append(n.rpcCall, message{route: route, data: v})
	return nil
}

// Push records a server push on route with payload v.
func (n *NetworkEntity) Push(route string, v any) error {
	n.messages = append(n.messages, message{route: route, data: v})
	return nil
}

// LastMid returns a fixed message ID of 1.
func (n *NetworkEntity) LastMid() uint64 {
	return 1
}

// Response records a response payload v.
func (n *NetworkEntity) Response(v any) error {
	n.responses = append(n.responses, v)
	return nil
}

// ResponseMid records a response payload v keyed by mid.
// It returns an error if mid has already been recorded.
func (n *NetworkEntity) ResponseMid(mid uint64, v any) error {
	if _, found := n.msgmap[mid]; found {
		return fmt.Errorf("mock: duplicate message id %d", mid)
	}
	n.msgmap[mid] = v
	return nil
}

// Close implements session.NetworkEntity by marking the mock entity as closed.
func (n *NetworkEntity) Close() error {
	n.closed = true
	return nil
}

// Kick implements session.Kicker by recording the kick reason and marking the
// mock entity as both kicked and closed.
func (n *NetworkEntity) Kick(reason string) error {
	n.kicked = true
	n.kickReason = reason
	n.closed = true
	return nil
}

// Closed reports whether Close or Kick has been called on the mock entity.
func (n *NetworkEntity) Closed() bool {
	return n.closed
}

// Kicked reports whether Kick has been called on the mock entity.
func (n *NetworkEntity) Kicked() bool {
	return n.kicked
}

// KickReason returns the reason recorded by the most recent Kick call.
func (n *NetworkEntity) KickReason() string {
	return n.kickReason
}

// RemoteAddr returns a mock NetAddr.
func (n *NetworkEntity) RemoteAddr() net.Addr {
	return NetAddr{}
}

// LastResponse returns the most recently recorded Response payload, or nil if
// none has been recorded.
func (n *NetworkEntity) LastResponse() any {
	if len(n.responses) == 0 {
		return nil
	}
	return n.responses[len(n.responses)-1]
}

// FindResponseByMID returns the payload recorded for mid via ResponseMid.
func (n *NetworkEntity) FindResponseByMID(mid uint64) any {
	return n.msgmap[mid]
}

// FindResponseByRoute returns the first payload pushed on route via Push, or
// nil if none matches.
func (n *NetworkEntity) FindResponseByRoute(route string) any {
	for i := range n.messages {
		if n.messages[i].route == route {
			return n.messages[i].data
		}
	}
	return nil
}
