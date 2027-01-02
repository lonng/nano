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

package session

import (
	"context"
	"errors"
	"maps"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// NetworkEntity abstracts the underlying client or cluster network connection
// backing a Session.
type NetworkEntity interface {
	Push(route string, v any) error
	Notify(route string, v any) error
	RespondMID(mid uint64, v any) error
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
// support synchronizing session identity and state back to an originating edge
// node.
type Syncer interface {
	Sync(uid int64, data map[string]any) error
}

// BatchPusher is an optional interface implemented by NetworkEntity types that
// can coalesce pushes targeting multiple sessions on the same remote edge into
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

var (
	// ErrInvalidUID is returned by Session.Bind when uid is less than 1.
	ErrInvalidUID = errors.New("session: invalid uid")
	// ErrCallUnsupported is returned by Session.Call when the underlying
	// NetworkEntity does not support synchronous request-response RPC calls.
	ErrCallUnsupported = errors.New("session: synchronous Call is not supported by network entity")
	// ErrNilSession is returned when a context or call is missing a *Session.
	ErrNilSession = errors.New("session: nil session")
	// ErrNoRequestMID is returned by Respond when ctx does not carry a non-zero
	// request message ID (for example, inside a Notify handler).
	ErrNoRequestMID = errors.New("session: cannot respond without a request message ID in context")
	// ErrReplyAlreadySent is returned when Respond is called more than once for
	// the same request context.
	ErrReplyAlreadySent = errors.New("session: reply already sent")
)

// Session represents a connected client session and stores per-connection
// key-value state for the duration of the connection.
type Session struct {
	sync.RWMutex
	id       int64
	uid      int64
	lastTime int64
	entity   NetworkEntity
	data     map[string]any
	router   *Router
	ctx      context.Context
	cancel   context.CancelFunc
	// Compare revisions instead of clearing a flag when a potentially slow
	// Sync returns. These counters are local; they never travel on the wire.
	revision atomic.Uint64
	synced   atomic.Uint64
}

// New creates and returns a new Session backed by entity with a globally unique
// Snowflake session ID.
func New(entity NetworkEntity) *Session {
	return NewWithID(Connections.SessionID(), entity)
}

// NewWithID creates and returns a new Session backed by entity using the
// specified session ID. It is primarily used by domain cluster nodes to mirror
// the originating edge session ID.
func NewWithID(id int64, entity NetworkEntity) *Session {
	ctx, cancel := context.WithCancel(context.Background())
	return &Session{
		id:       id,
		entity:   entity,
		data:     make(map[string]any),
		lastTime: time.Now().Unix(),
		router:   newRouter(),
		ctx:      ctx,
		cancel:   cancel,
	}
}

// Context returns a context tied to the lifetime of the session.
// It is canceled automatically when the session closes or is kicked.
func (s *Session) Context() context.Context {
	if s == nil || s.ctx == nil {
		return context.Background()
	}
	return s.ctx
}

func (s *Session) cancelContext() {
	if s != nil && s.cancel != nil {
		s.cancel()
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

// Notify forwards a fire-and-forget notify message to a remote cluster service
// on route.
func (s *Session) Notify(route string, v any) error {
	return s.entity.Notify(route, v)
}

// Call invokes a location-transparent, session-scoped request-response call on
// route, serializing req and decoding the handler's response into resp (when
// non-nil).
//
// When route is hosted in the local process, Call dispatches onto the target
// component's scheduler lane (running inline when already on the same lane to
// avoid self-deadlock). When route is hosted remotely, Call forwards over gRPC
// anchored to this session's identity, UID, and sticky router.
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

// Respond sends v as the response to the request carried by ctx using the
// immutable message ID stored in ctx.
//
// Calling Respond more than once for the same request context returns
// ErrReplyAlreadySent. Calling Respond on a context without a non-zero request
// message ID (such as a Notify) returns ErrNoRequestMID.
//
// Note: handlers with signature func(ctx, s, req) (*Resp, error) do not need
// to call Respond manually; Nano sends the returned *Resp automatically.
func (s *Session) Respond(ctx context.Context, v any) error {
	if s == nil {
		return ErrNilSession
	}
	meta, ok := requestMetaFromContext(ctx)
	if !ok || meta.mid == 0 {
		return ErrNoRequestMID
	}
	if meta.replied != nil && !meta.replied.CompareAndSwap(false, true) {
		return ErrReplyAlreadySent
	}
	if meta.respond != nil {
		return meta.respond(v)
	}
	if s.entity == nil {
		return ErrNilSession
	}
	return s.entity.RespondMID(meta.mid, v)
}

// ID returns the unique session identifier.
func (s *Session) ID() int64 {
	return s.id
}

// UID returns the user identifier bound to the session, or 0 if unbound.
func (s *Session) UID() int64 {
	return atomic.LoadInt64(&s.uid)
}

// Bind associates a positive user identifier with the session.
// It returns ErrInvalidUID if uid < 1.
func (s *Session) Bind(uid int64) error {
	if uid < 1 {
		return ErrInvalidUID
	}

	oldUID := atomic.SwapInt64(&s.uid, uid)
	if oldUID != uid {
		s.revision.Add(1)
		Lifetime.Bind(s, oldUID, uid)
	}
	return nil
}

// Close closes the underlying network connection and cancels the session
// context. Session key-value data is not automatically cleared; clean up
// application state in a component.SessionCloser or Lifetime.OnClosed callback
// if needed.
func (s *Session) Close() {
	s.cancelContext()
	if s.entity != nil {
		_ = s.entity.Close()
	}
}

// Kick sends a protocol-level kick notification with an optional reason before
// closing the underlying network connection and canceling the session context.
// If the underlying NetworkEntity does not implement Kicker, Kick falls back to
// closing the connection.
func (s *Session) Kick(reason string) error {
	s.cancelContext()
	if s.entity == nil {
		return nil
	}
	if kicker, ok := s.entity.(Kicker); ok {
		return kicker.Kick(reason)
	}
	return s.entity.Close()
}

// Sync pushes the session's bound UID and key-value state back to the
// originating edge node when running on a domain cluster node. In unified
// mode (or when the underlying NetworkEntity does not implement Syncer), Sync
// is a no-op and returns nil.
func (s *Session) Sync() error {
	if s.entity == nil {
		return nil
	}
	// Capture the revision before reading either field. An intervening
	// mutation may cause a redundant sync, but cannot be acknowledged early.
	rev := s.revision.Load()
	if syncer, ok := s.entity.(Syncer); ok {
		if err := syncer.Sync(s.UID(), s.State()); err != nil {
			return err
		}
	}
	// Record the last completion, not a high-water mark: if an older
	// snapshot finishes last, the next dirty check must resend current state.
	s.synced.Store(rev)
	return nil
}

// SyncIfDirty invokes Sync only when the session's UID or key-value state has
// changed since the last successful Sync or MarkClean call. Cluster dispatch
// calls this automatically after handlers complete.
func (s *Session) SyncIfDirty() error {
	if s == nil || s.revision.Load() == s.synced.Load() {
		return nil
	}
	return s.Sync()
}

// MarkClean clears the session's dirty flag without performing a remote sync.
func (s *Session) MarkClean() {
	if s != nil {
		s.synced.Store(s.revision.Load())
	}
}

// RemoteAddr returns the remote network address of the client connection.
func (s *Session) RemoteAddr() net.Addr {
	return s.entity.RemoteAddr()
}

// Delete removes the value associated with key from the session store.
func (s *Session) Delete(key string) {
	s.Lock()
	defer s.Unlock()

	if _, exists := s.data[key]; exists {
		delete(s.data, key)
		s.revision.Add(1)
	}
}

// Set associates value with key in the session store.
func (s *Session) Set(key string, value any) {
	s.Lock()
	defer s.Unlock()

	s.data[key] = value
	s.revision.Add(1)
}

// Has reports whether key exists in the session store.
func (s *Session) Has(key string) bool {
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
	} else {
		s.data = maps.Clone(data)
	}
	s.revision.Add(1)
}

// Clear resets the bound UID to 0 and removes all entries from the session
// store.
func (s *Session) Clear() {
	s.Lock()
	defer s.Unlock()

	atomic.StoreInt64(&s.uid, 0)
	s.data = make(map[string]any)
	s.revision.Add(1)
}
