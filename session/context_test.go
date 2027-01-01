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
	"net"
	"sync"
	"testing"

	"github.com/nano-ecosystem/nano/scheduler"
)

type recordingEntity struct {
	mu        sync.Mutex
	responses map[uint64]any
	syncCount int
	syncedUID int64
	syncedMap map[string]any
	closed    bool
	kicked    string
}

func (e *recordingEntity) ID() int64 { return 1 }
func (e *recordingEntity) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1234}
}
func (e *recordingEntity) Push(string, any) error   { return nil }
func (e *recordingEntity) Notify(string, any) error { return nil }
func (e *recordingEntity) RespondMID(mid uint64, v any) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.responses == nil {
		e.responses = make(map[uint64]any)
	}
	e.responses[mid] = v
	return nil
}
func (e *recordingEntity) Close() error {
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
	return nil
}
func (e *recordingEntity) Kick(reason string) error {
	e.mu.Lock()
	e.kicked = reason
	e.mu.Unlock()
	return nil
}
func (e *recordingEntity) Sync(uid int64, data map[string]any) error {
	e.mu.Lock()
	e.syncCount++
	e.syncedUID = uid
	e.syncedMap = data
	e.mu.Unlock()
	return nil
}

func TestRequestContextImmutableMIDAndGuards(t *testing.T) {
	ent := &recordingEntity{}
	s := New(ent)
	lane := scheduler.NewLane()
	defer lane.Close()

	// Two interleaved requests on the SAME session carry distinct immutable MIDs.
	ctx1 := WithRequestContext(s.Context(), s, 101, "Shop.Buy", lane, nil)
	ctx2 := WithRequestContext(s.Context(), s, 202, "Shop.Sell", lane, nil)

	if gotSess, ok := FromContext(ctx1); !ok || gotSess != s {
		t.Fatal("FromContext did not return expected session")
	}
	if mid, ok := MIDFromContext(ctx1); !ok || mid != 101 {
		t.Fatalf("MIDFromContext(ctx1) = (%d, %v), want (101, true)", mid, ok)
	}
	if route := RouteFromContext(ctx2); route != "Shop.Sell" {
		t.Fatalf("RouteFromContext(ctx2) = %q, want Shop.Sell", route)
	}
	if scheduler.LaneIDFromContext(ctx1) != lane.LaneID() {
		t.Fatalf("LaneIDFromContext = %q, want %q", scheduler.LaneIDFromContext(ctx1), lane.LaneID())
	}

	// Out-of-order responses hit the exact originating MID without cross-wiring.
	if err := s.Respond(ctx2, "reply-2"); err != nil {
		t.Fatalf("Respond(ctx2) failed: %v", err)
	}
	if err := s.Respond(ctx1, "reply-1"); err != nil {
		t.Fatalf("Respond(ctx1) failed: %v", err)
	}
	if ent.responses[101] != "reply-1" || ent.responses[202] != "reply-2" {
		t.Fatalf("responses = %#v, want 101=reply-1 and 202=reply-2", ent.responses)
	}

	// Double Respond returns ErrReplyAlreadySent.
	if err := s.Respond(ctx1, "dup"); !errors.Is(err, ErrReplyAlreadySent) {
		t.Fatalf("duplicate Respond err = %v, want ErrReplyAlreadySent", err)
	}

	// Bare context or zero MID (Notify) returns ErrNoRequestMID.
	if err := s.Respond(context.Background(), "no-mid"); !errors.Is(err, ErrNoRequestMID) {
		t.Fatalf("bare context Respond err = %v, want ErrNoRequestMID", err)
	}
	notifyCtx := WithRequestContext(s.Context(), s, 0, "Chat.Notify", lane, nil)
	if err := s.Respond(notifyCtx, "notify"); !errors.Is(err, ErrNoRequestMID) {
		t.Fatalf("zero-MID Respond err = %v, want ErrNoRequestMID", err)
	}

	// Nil session returns ErrNilSession.
	var nilSess *Session
	if err := nilSess.Respond(ctx1, "x"); !errors.Is(err, ErrNilSession) {
		t.Fatalf("nil session Respond err = %v, want ErrNilSession", err)
	}
}

func TestSessionContextAutoCancels(t *testing.T) {
	s1 := New(&recordingEntity{})
	ctx1 := s1.Context()
	if ctx1.Err() != nil {
		t.Fatalf("expected active session context, got %v", ctx1.Err())
	}
	s1.Close()
	if ctx1.Err() == nil {
		t.Fatal("expected s1.Context() to cancel on Close()")
	}

	s2 := New(&recordingEntity{})
	ctx2 := s2.Context()
	if err := s2.Kick("bye"); err != nil {
		t.Fatalf("Kick failed: %v", err)
	}
	if ctx2.Err() == nil {
		t.Fatal("expected s2.Context() to cancel on Kick()")
	}

	s3 := New(&recordingEntity{})
	ctx3 := s3.Context()
	Lifetime.Close(s3)
	if ctx3.Err() == nil {
		t.Fatal("expected s3.Context() to cancel on Lifetime.Close()")
	}
}

func TestSessionDirtyTrackingAndSyncIfDirty(t *testing.T) {
	ent := &recordingEntity{}
	s := New(ent)

	// Fresh session is clean -> SyncIfDirty does not call Sync.
	if err := s.SyncIfDirty(); err != nil {
		t.Fatalf("SyncIfDirty clean failed: %v", err)
	}
	if ent.syncCount != 0 {
		t.Fatalf("syncCount = %d, want 0", ent.syncCount)
	}

	// Set marks dirty -> SyncIfDirty syncs once and clears flag.
	s.Set("role", "warrior")
	if err := s.SyncIfDirty(); err != nil {
		t.Fatalf("SyncIfDirty after Set failed: %v", err)
	}
	if ent.syncCount != 1 || ent.syncedMap["role"] != "warrior" {
		t.Fatalf("unexpected sync state: count=%d map=%v", ent.syncCount, ent.syncedMap)
	}
	if err := s.SyncIfDirty(); err != nil {
		t.Fatalf("second SyncIfDirty failed: %v", err)
	}
	if ent.syncCount != 1 {
		t.Fatalf("syncCount after clean SyncIfDirty = %d, want 1", ent.syncCount)
	}

	// Bind marks dirty; MarkClean suppresses sync.
	if err := s.Bind(99); err != nil {
		t.Fatalf("Bind failed: %v", err)
	}
	s.MarkClean()
	if err := s.SyncIfDirty(); err != nil {
		t.Fatalf("SyncIfDirty after MarkClean failed: %v", err)
	}
	if ent.syncCount != 1 {
		t.Fatalf("syncCount after MarkClean = %d, want 1", ent.syncCount)
	}

	// Delete marks dirty -> SyncIfDirty syncs.
	s.Delete("role")
	if err := s.SyncIfDirty(); err != nil {
		t.Fatalf("SyncIfDirty after Delete failed: %v", err)
	}
	if ent.syncCount != 2 || ent.syncedUID != 99 {
		t.Fatalf("unexpected sync after Delete: count=%d uid=%d", ent.syncCount, ent.syncedUID)
	}
}
