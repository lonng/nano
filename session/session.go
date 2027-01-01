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

// Package session manages client session state, user ID bindings, remote
// service routing, and session lifecycle callbacks.
package session

import (
	"context"
	"errors"
	"maps"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano/service"
)

// NetworkEntity abstracts the underlying client or cluster network connection
// backing a Session.
type NetworkEntity interface {
	Push(route string, v any) error
	RPC(route string, v any) error
	LastMid() uint64
	Response(v any) error
	ResponseMid(mid uint64, v any) error
	Close() error
	RemoteAddr() net.Addr
}

// Kicker is an optional interface implemented by NetworkEntity types that
// support sending a protocol-level kick notification before closing the
// connection.
type Kicker interface {
	Kick(reason string) error
}

// Syncer is an optional interface implemented by NetworkEntity types that
// support synchronizing session identity and state back to an originating gate
// node.
type Syncer interface {
	Sync(uid int64, data map[string]any) error
}

// BatchPusher is an optional interface implemented by NetworkEntity types that
// can coalesce pushes targeting multiple sessions on the same remote gate into
// a single batch RPC.
type BatchPusher interface {
	BatchKey() string
	BatchPush(sessionIDs []int64, route string, data []byte) error
}

// Caller is an optional interface implemented by NetworkEntity types that
// support synchronous session-scoped request-response RPC calls.
type Caller interface {
	Call(ctx context.Context, route string, req, resp any) error
}

// ErrIllegalUID is returned by Session.Bind when uid is less than 1.
var ErrIllegalUID = errors.New("session: illegal uid")

// ErrCallUnsupported is returned by Session.Call when the underlying
// NetworkEntity does not support synchronous request-response RPC calls.
var ErrCallUnsupported = errors.New("session: synchronous Call is not supported by network entity")

// Session represents a connected client session and stores per-connection
// key-value state for the duration of the connection. A *Session is passed as
// the first argument to every component handler.
type Session struct {
	sync.RWMutex
	id       int64
	uid      int64
	lastTime int64
	entity   NetworkEntity
	data     map[string]any
	router   *Router
}

// New creates and returns a new Session backed by entity with a globally unique
// Snowflake session ID.
func New(entity NetworkEntity) *Session {
	return NewWithID(service.Connections.SessionID(), entity)
}

// NewWithID creates and returns a new Session backed by entity using the
// specified session ID. It is primarily used by backend cluster nodes to mirror
// the originating gate session ID.
func NewWithID(id int64, entity NetworkEntity) *Session {
	return &Session{
		id:       id,
		entity:   entity,
		data:     make(map[string]any),
		lastTime: time.Now().Unix(),
		router:   newRouter(),
	}
}

// NetworkEntity returns the underlying NetworkEntity associated with the
// session.
func (s *Session) NetworkEntity() NetworkEntity {
	return s.entity
}

// Router returns the session's remote service router.
func (s *Session) Router() *Router {
	return s.router
}

// RPC forwards a notify message to a remote cluster service on route.
func (s *Session) RPC(route string, v any) error {
	return s.entity.RPC(route, v)
}

// Call invokes a session-scoped request-response RPC on route, serializing req
// and decoding the remote handler's response into resp (when non-nil).
// Calls remain anchored to this session's identity, UID, and sticky router.
func (s *Session) Call(ctx context.Context, route string, req, resp any) error {
	if s.entity == nil {
		return ErrCallUnsupported
	}
	caller, ok := s.entity.(Caller)
	if !ok {
		return ErrCallUnsupported
	}
	return caller.Call(ctx, route, req, resp)
}

// Push sends a server-initiated message to the client on route.
func (s *Session) Push(route string, v any) error {
	return s.entity.Push(route, v)
}

// Response sends a response to the client's most recent request message.
func (s *Session) Response(v any) error {
	return s.entity.Response(v)
}

// ResponseMID sends a response to the client request identified by mid.
func (s *Session) ResponseMID(mid uint64, v any) error {
	return s.entity.ResponseMid(mid, v)
}

// ID returns the unique session identifier.
func (s *Session) ID() int64 {
	return s.id
}

// UID returns the user identifier bound to the session, or 0 if unbound.
func (s *Session) UID() int64 {
	return atomic.LoadInt64(&s.uid)
}

// LastMid returns the message ID of the most recent request handled for the
// session.
func (s *Session) LastMid() uint64 {
	return s.entity.LastMid()
}

// Bind associates a positive user identifier with the session.
// It returns ErrIllegalUID if uid < 1.
func (s *Session) Bind(uid int64) error {
	if uid < 1 {
		return ErrIllegalUID
	}

	oldUID := atomic.SwapInt64(&s.uid, uid)
	if oldUID != uid {
		Lifetime.Bind(s, oldUID, uid)
	}
	return nil
}

// Close closes the underlying network connection. Session key-value data is not
// automatically cleared; clean up application state in a Lifetime.OnClosed
// callback if needed.
func (s *Session) Close() {
	if s.entity != nil {
		_ = s.entity.Close()
	}
}

// Kick sends a protocol-level kick notification with an optional reason before
// closing the underlying network connection. If the underlying NetworkEntity
// does not implement Kicker, Kick falls back to closing the connection.
func (s *Session) Kick(reason string) error {
	if s.entity == nil {
		return nil
	}
	if kicker, ok := s.entity.(Kicker); ok {
		return kicker.Kick(reason)
	}
	return s.entity.Close()
}

// Sync pushes the session's bound UID and key-value state back to the
// originating gate node when running on a backend cluster node. In standalone
// mode (or when the underlying NetworkEntity does not implement Syncer), Sync
// is a no-op and returns nil.
func (s *Session) Sync() error {
	if s.entity == nil {
		return nil
	}
	syncer, ok := s.entity.(Syncer)
	if !ok {
		return nil
	}
	return syncer.Sync(s.UID(), s.State())
}

// RemoteAddr returns the remote network address of the client connection.
func (s *Session) RemoteAddr() net.Addr {
	return s.entity.RemoteAddr()
}

// Remove deletes the value associated with key from the session store.
func (s *Session) Remove(key string) {
	s.Lock()
	defer s.Unlock()

	delete(s.data, key)
}

// Set associates value with key in the session store.
func (s *Session) Set(key string, value any) {
	s.Lock()
	defer s.Unlock()

	s.data[key] = value
}

// HasKey reports whether key exists in the session store.
func (s *Session) HasKey(key string) bool {
	s.RLock()
	defer s.RUnlock()

	_, has := s.data[key]
	return has
}

func getTyped[T any](s *Session, key string) T {
	s.RLock()
	defer s.RUnlock()

	var zero T
	v, ok := s.data[key]
	if !ok {
		return zero
	}
	typed, ok := v.(T)
	if !ok {
		return zero
	}
	return typed
}

// Int returns the value associated with key as an int, or 0 if absent or of a
// different type.
func (s *Session) Int(key string) int { return getTyped[int](s, key) }

// Int8 returns the value associated with key as an int8, or 0 if absent or of a
// different type.
func (s *Session) Int8(key string) int8 { return getTyped[int8](s, key) }

// Int16 returns the value associated with key as an int16, or 0 if absent or of
// a different type.
func (s *Session) Int16(key string) int16 { return getTyped[int16](s, key) }

// Int32 returns the value associated with key as an int32, or 0 if absent or of
// a different type.
func (s *Session) Int32(key string) int32 { return getTyped[int32](s, key) }

// Int64 returns the value associated with key as an int64, or 0 if absent or of
// a different type.
func (s *Session) Int64(key string) int64 { return getTyped[int64](s, key) }

// Uint returns the value associated with key as a uint, or 0 if absent or of a
// different type.
func (s *Session) Uint(key string) uint { return getTyped[uint](s, key) }

// Uint8 returns the value associated with key as a uint8, or 0 if absent or of
// a different type.
func (s *Session) Uint8(key string) uint8 { return getTyped[uint8](s, key) }

// Uint16 returns the value associated with key as a uint16, or 0 if absent or
// of a different type.
func (s *Session) Uint16(key string) uint16 { return getTyped[uint16](s, key) }

// Uint32 returns the value associated with key as a uint32, or 0 if absent or
// of a different type.
func (s *Session) Uint32(key string) uint32 { return getTyped[uint32](s, key) }

// Uint64 returns the value associated with key as a uint64, or 0 if absent or
// of a different type.
func (s *Session) Uint64(key string) uint64 { return getTyped[uint64](s, key) }

// Float32 returns the value associated with key as a float32, or 0 if absent or
// of a different type.
func (s *Session) Float32(key string) float32 { return getTyped[float32](s, key) }

// Float64 returns the value associated with key as a float64, or 0 if absent or
// of a different type.
func (s *Session) Float64(key string) float64 { return getTyped[float64](s, key) }

// String returns the value associated with key as a string, or "" if absent or
// of a different type.
func (s *Session) String(key string) string { return getTyped[string](s, key) }

// Value returns the raw value associated with key, or nil if absent.
func (s *Session) Value(key string) any {
	s.RLock()
	defer s.RUnlock()

	return s.data[key]
}

// State returns a shallow copy of the session's key-value store.
func (s *Session) State() map[string]any {
	s.RLock()
	defer s.RUnlock()

	return maps.Clone(s.data)
}

// Restore replaces the session's key-value store with a shallow copy of data,
// typically used when restoring session state after a reconnect.
func (s *Session) Restore(data map[string]any) {
	s.Lock()
	defer s.Unlock()

	if data == nil {
		s.data = make(map[string]any)
		return
	}
	s.data = maps.Clone(data)
}

// Clear resets the bound UID to 0 and removes all entries from the session
// store.
func (s *Session) Clear() {
	s.Lock()
	defer s.Unlock()

	atomic.StoreInt64(&s.uid, 0)
	s.data = make(map[string]any)
}
