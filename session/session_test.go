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
	"errors"
	"maps"
	"net"
	"testing"
)

func TestNewSession(t *testing.T) {
	s := New(nil)
	if s.ID() < 1 {
		t.Fatalf("expected positive session ID, got %d", s.ID())
	}
}

func TestSessionBind(t *testing.T) {
	s := New(nil)
	if err := s.Bind(0); !errors.Is(err, ErrInvalidUID) {
		t.Fatalf("expected ErrInvalidUID for uid=0, got %v", err)
	}
	if err := s.Bind(-1); !errors.Is(err, ErrInvalidUID) {
		t.Fatalf("expected ErrInvalidUID for uid=-1, got %v", err)
	}

	uids := []int64{100, 1000, 10000000}
	for _, uid := range uids {
		if err := s.Bind(uid); err != nil {
			t.Fatalf("Bind(%d) failed: %v", uid, err)
		}
		if s.UID() != uid {
			t.Fatalf("UID() = %d, want %d", s.UID(), uid)
		}
	}
}

func TestSessionTypedGettersAndClear(t *testing.T) {
	s := New(nil)
	if err := s.Bind(42); err != nil {
		t.Fatal(err)
	}

	s.Set("str", "world")
	s.Set("f32", float32(1.25))
	s.Set("f64", float64(2.5))
	s.Set("int", 234)
	s.Set("i8", int8(123))
	s.Set("i16", int16(3245))
	s.Set("i32", int32(5454))
	s.Set("i64", int64(444454))
	s.Set("uint", uint(24254))
	s.Set("u8", uint8(34))
	s.Set("u16", uint16(4645))
	s.Set("u32", uint32(12365))
	s.Set("u64", uint64(1000))

	if !s.Has("str") || s.String("str") != "world" {
		t.Fatalf("String() = %q, want world", s.String("str"))
	}
	if s.Float32("f32") != 1.25 || s.Float64("f64") != 2.5 {
		t.Fatal("float getter mismatch")
	}
	if s.Int("int") != 234 || s.Int8("i8") != 123 || s.Int16("i16") != 3245 || s.Int32("i32") != 5454 || s.Int64("i64") != 444454 {
		t.Fatal("signed int getter mismatch")
	}
	if s.Uint("uint") != 24254 || s.Uint8("u8") != 34 || s.Uint16("u16") != 4645 || s.Uint32("u32") != 12365 || s.Uint64("u64") != 1000 {
		t.Fatal("unsigned int getter mismatch")
	}
	if s.Int("str") != 0 || s.String("int") != "" {
		t.Fatal("expected zero value on type mismatch")
	}

	s.Delete("str")
	if s.Has("str") {
		t.Fatal("expected key str to be deleted")
	}

	state := s.State()
	state["mutated"] = true
	if s.Has("mutated") {
		t.Fatal("State() must return an isolated copy")
	}

	s2 := New(nil)
	s2.Restore(state)
	if s2.Uint64("u64") != 1000 {
		t.Fatalf("Restore failed: got %d, want 1000", s2.Uint64("u64"))
	}

	s.Clear()
	if s.UID() != 0 || s.Has("u64") {
		t.Fatal("Clear did not reset uid and data")
	}
}

func TestRouter(t *testing.T) {
	r := newRouter()
	if _, ok := r.Find("room"); ok {
		t.Fatal("expected empty router")
	}
	r.Bind("room", "127.0.0.1:9000")
	addr, ok := r.Find("room")
	if !ok || addr != "127.0.0.1:9000" {
		t.Fatalf("Find(room) = (%q, %v), want (127.0.0.1:9000, true)", addr, ok)
	}
	r.Delete("room")
	if _, ok := r.Find("room"); ok {
		t.Fatal("expected binding to be deleted")
	}

	r.Bind("room", "127.0.0.1:9001")
	r.Bind("chat", "127.0.0.1:9001")
	r.Bind("auth", "127.0.0.1:9002")
	addrs := r.Addresses()
	if len(addrs) != 2 {
		t.Fatalf("expected 2 deduplicated addresses, got %v", addrs)
	}
	r.DeleteAddress("127.0.0.1:9001")
	if _, ok := r.Find("room"); ok {
		t.Fatal("expected room binding to be invalidated")
	}
	if _, ok := r.Find("chat"); ok {
		t.Fatal("expected chat binding to be invalidated")
	}
	if addr, ok := r.Find("auth"); !ok || addr != "127.0.0.1:9002" {
		t.Fatalf("expected auth binding preserved, got (%q, %v)", addr, ok)
	}
}

type syncableEntity struct {
	closeOnlyEntity
	syncedUID  int64
	syncedData map[string]any
}

func (e *syncableEntity) Sync(uid int64, data map[string]any) error {
	e.syncedUID = uid
	e.syncedData = data
	return nil
}

func TestNewWithIDAndSync(t *testing.T) {
	ent := &syncableEntity{}
	s := NewWithID(777888, ent)
	if s.ID() != 777888 {
		t.Fatalf("ID() = %d, want 777888", s.ID())
	}
	if err := s.Bind(42); err != nil {
		t.Fatal(err)
	}
	s.Set("role", "captain")
	if err := s.Sync(); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if ent.syncedUID != 42 || ent.syncedData["role"] != "captain" {
		t.Fatalf("unexpected synced state: uid=%d data=%v", ent.syncedUID, ent.syncedData)
	}

	// Non-Syncer entity is a no-op.
	if err := New(&closeOnlyEntity{}).Sync(); err != nil {
		t.Fatalf("expected no-op Sync on non-Syncer, got %v", err)
	}
}

type closeOnlyEntity struct {
	closed bool
}

func (e *closeOnlyEntity) Push(string, any) error       { return nil }
func (e *closeOnlyEntity) Notify(string, any) error     { return nil }
func (e *closeOnlyEntity) RespondMID(uint64, any) error { return nil }
func (e *closeOnlyEntity) Close() error                 { e.closed = true; return nil }
func (e *closeOnlyEntity) RemoteAddr() net.Addr         { return nil }

type kickableEntity struct {
	closeOnlyEntity
	kicked bool
	reason string
}

func (e *kickableEntity) Kick(reason string) error {
	e.kicked = true
	e.reason = reason
	e.closed = true
	return nil
}

func TestSessionKick(t *testing.T) {
	// Nil entity is a safe no-op.
	if err := New(nil).Kick("ignored"); err != nil {
		t.Fatalf("Kick on nil entity failed: %v", err)
	}

	// Non-Kicker entity falls back to Close.
	closeOnly := &closeOnlyEntity{}
	if err := New(closeOnly).Kick("fallback"); err != nil {
		t.Fatalf("Kick fallback failed: %v", err)
	}
	if !closeOnly.closed {
		t.Fatal("expected fallback Kick to close entity")
	}

	// Kicker entity receives the kick reason directly.
	kickable := &kickableEntity{}
	if err := New(kickable).Kick("duplicate login"); err != nil {
		t.Fatalf("Kick on Kicker failed: %v", err)
	}
	if !kickable.kicked || !kickable.closed || kickable.reason != "duplicate login" {
		t.Fatalf("unexpected kick state: kicked=%v closed=%v reason=%q",
			kickable.kicked, kickable.closed, kickable.reason)
	}
}

type controlledSyncEntity struct {
	closeOnlyEntity
	sync func(int64, map[string]any) error
}

func (e *controlledSyncEntity) Sync(uid int64, data map[string]any) error {
	return e.sync(uid, data)
}

func TestSyncKeepsInFlightMutationsDirty(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Session)
	}{
		{"Set", func(s *Session) { s.Set("role", "knight") }},
		{"Delete", func(s *Session) { s.Delete("role") }},
		{"Bind", func(s *Session) { _ = s.Bind(42) }},
		{"Restore", func(s *Session) { s.Restore(map[string]any{"rank": 3}) }},
		{"Clear", func(s *Session) { s.Clear() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ent := &controlledSyncEntity{}
			s := New(ent)
			s.Set("role", "mage")

			var calls int
			ent.sync = func(uid int64, data map[string]any) error {
				calls++
				if calls == 1 {
					// Mutate after snapshot capture but before its acknowledgement.
					tc.mutate(s)
				} else if uid != s.UID() || !maps.Equal(data, s.State()) {
					t.Errorf("stale retry: uid=%d data=%v", uid, data)
				}
				return nil
			}
			for range 3 {
				if err := s.SyncIfDirty(); err != nil {
					t.Fatal(err)
				}
			}
			if calls != 2 {
				t.Fatalf("sync calls = %d, want 2 (original and follow-up)", calls)
			}
		})
	}
}

func TestSyncOlderCompletionDoesNotHideNewerState(t *testing.T) {
	ent := &controlledSyncEntity{}
	s := New(ent)
	s.Set("turn", 1)
	started, release := make(chan struct{}), make(chan struct{})
	var applied int
	ent.sync = func(_ int64, data map[string]any) error {
		turn := data["turn"].(int)
		if turn == 1 {
			close(started)
			<-release
		}
		applied = turn
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- s.Sync() }()
	<-started
	s.Set("turn", 2)
	err := s.SyncIfDirty()
	close(release)
	if firstErr := <-done; firstErr != nil || err != nil {
		t.Fatalf("sync errors: first=%v second=%v", firstErr, err)
	}
	if err := s.SyncIfDirty(); err != nil {
		t.Fatal(err)
	}
	if applied != 2 {
		t.Fatalf("last applied turn = %d, want 2", applied)
	}
}

func TestSyncRetriesFailure(t *testing.T) {
	offline := errors.New("offline")
	attempts := 0
	s := New(&controlledSyncEntity{sync: func(_ int64, _ map[string]any) error {
		attempts++
		if attempts == 1 {
			return offline
		}
		return nil
	}})
	s.Set("ready", true)
	if err := s.SyncIfDirty(); !errors.Is(err, offline) {
		t.Fatalf("first sync error = %v, want %v", err, offline)
	}
	for range 2 {
		if err := s.SyncIfDirty(); err != nil {
			t.Fatal(err)
		}
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func BenchmarkSessionSyncIfDirty(b *testing.B) {
	s := New(&syncableEntity{})
	b.Run("clean", func(b *testing.B) {
		for b.Loop() {
			_ = s.SyncIfDirty()
		}
	})
	b.Run("set-and-sync", func(b *testing.B) {
		for b.Loop() {
			s.Set("room", "lobby")
			_ = s.SyncIfDirty()
		}
	})
}
