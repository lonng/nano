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

// Package nanotest provides concurrency-safe in-memory test doubles for unit
// testing Nano components and handlers without opening network sockets.
package nanotest

import (
	"fmt"
	"net"
	"sync"

	"github.com/nano-ecosystem/nano/session"
)

// NetAddr is a mock implementation of net.Addr.
type NetAddr struct{}

// Network implements net.Addr.
func (NetAddr) Network() string { return "nanotest" }

// String implements net.Addr.
func (NetAddr) String() string { return "nanotest-addr" }

type recordedMessage struct {
	route string
	data  any
}

// NetworkEntity is a concurrency-safe, in-memory implementation of
// session.NetworkEntity and session.Kicker for unit testing Nano handlers.
type NetworkEntity struct {
	mu         sync.RWMutex
	messages   []recordedMessage
	responses  []any
	msgmap     map[uint64]any
	notifies   []recordedMessage
	closed     bool
	kicked     bool
	kickReason string
}

// NewNetworkEntity returns a new initialized in-memory NetworkEntity.
func NewNetworkEntity() *NetworkEntity {
	return &NetworkEntity{
		msgmap: make(map[uint64]any),
	}
}

// NewSession creates a *session.Session backed by a fresh in-memory
// NetworkEntity, returning both for assertions in unit tests.
func NewSession() (*session.Session, *NetworkEntity) {
	ent := NewNetworkEntity()
	return session.New(ent), ent
}

// Notify records an outbound cluster notify call on route with payload v.
func (n *NetworkEntity) Notify(route string, v any) error {
	n.mu.Lock()
	n.notifies = append(n.notifies, recordedMessage{route: route, data: v})
	n.mu.Unlock()
	return nil
}

// Push records a server push on route with payload v.
func (n *NetworkEntity) Push(route string, v any) error {
	n.mu.Lock()
	n.messages = append(n.messages, recordedMessage{route: route, data: v})
	n.mu.Unlock()
	return nil
}

// LastMID returns a fixed message ID of 1.
func (n *NetworkEntity) LastMID() uint64 {
	return 1
}

// Respond records a response payload v.
func (n *NetworkEntity) Respond(v any) error {
	n.mu.Lock()
	n.responses = append(n.responses, v)
	n.mu.Unlock()
	return nil
}

// RespondMID records a response payload v keyed by mid.
// It returns an error if mid has already been recorded.
func (n *NetworkEntity) RespondMID(mid uint64, v any) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, found := n.msgmap[mid]; found {
		return fmt.Errorf("nanotest: duplicate message id %d", mid)
	}
	n.msgmap[mid] = v
	return nil
}

// Close implements session.NetworkEntity by marking the entity as closed.
func (n *NetworkEntity) Close() error {
	n.mu.Lock()
	n.closed = true
	n.mu.Unlock()
	return nil
}

// Kick implements session.Kicker by recording the kick reason and marking the
// entity as both kicked and closed.
func (n *NetworkEntity) Kick(reason string) error {
	n.mu.Lock()
	n.kicked = true
	n.kickReason = reason
	n.closed = true
	n.mu.Unlock()
	return nil
}

// Closed reports whether Close or Kick has been called on the entity.
func (n *NetworkEntity) Closed() bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.closed
}

// Kicked reports whether Kick has been called on the entity.
func (n *NetworkEntity) Kicked() bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.kicked
}

// KickReason returns the reason recorded by the most recent Kick call.
func (n *NetworkEntity) KickReason() string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.kickReason
}

// RemoteAddr returns a NetAddr.
func (n *NetworkEntity) RemoteAddr() net.Addr {
	return NetAddr{}
}

// LastResponse returns the most recently recorded Respond payload, or nil if
// none has been recorded.
func (n *NetworkEntity) LastResponse() any {
	n.mu.RLock()
	defer n.mu.RUnlock()
	if len(n.responses) == 0 {
		return nil
	}
	return n.responses[len(n.responses)-1]
}

// FindResponseByMID returns the payload recorded for mid via RespondMID.
func (n *NetworkEntity) FindResponseByMID(mid uint64) any {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.msgmap[mid]
}

// FindResponseByRoute returns the first payload pushed on route via Push, or
// nil if none matches.
func (n *NetworkEntity) FindResponseByRoute(route string) any {
	n.mu.RLock()
	defer n.mu.RUnlock()
	for i := range n.messages {
		if n.messages[i].route == route {
			return n.messages[i].data
		}
	}
	return nil
}
