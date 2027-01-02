package session

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestLifetimeCallbackSnapshot(t *testing.T) {
	var lt lifetime
	var order []string
	var remove func()
	lt.OnClosed(func(s *Session) {
		if !errors.Is(s.Context().Err(), context.Canceled) {
			t.Error("callback ran before cancellation")
		}
		order = append(order, "first")
		remove()
	})
	remove = lt.OnClosedCancel(func(*Session) { order = append(order, "second") })
	lt.Close(New(nil))
	remove()
	lt.Close(New(nil))
	if !slices.Equal(order, []string{"first", "second", "first"}) {
		t.Fatalf("callback order: %v", order)
	}
	lt.OnBound(func(s *Session, from, to int64) {
		if from != 7 || to != 8 || s.ID() != 15 {
			t.Error("wrong bind event")
		}
		order = append(order, "bound")
	})
	lt.Bind(NewWithID(15, nil), 7, 8)
	if !slices.Equal(order, []string{"first", "second", "first", "bound"}) {
		t.Fatal(order)
	}
}

func TestFailedSyncDuringClose(t *testing.T) {
	entered := make(chan struct{})
	resume := make(chan struct{})
	failure := errors.New("lost acknowledgement")
	entity := &controlledSyncEntity{}
	s := New(entity)
	s.Set("score", 1)
	var calls int
	entity.sync = func(_ int64, state map[string]any) error {
		calls++
		if calls == 1 {
			close(entered)
			<-resume
			if state["score"] != 1 {
				t.Error("in-flight snapshot changed")
			}
			return failure
		}
		if state["score"] != 2 {
			t.Error("retry missed new state")
		}
		return nil
	}
	finished := make(chan error, 1)
	go func() { finished <- s.SyncIfDirty() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("sync stalled")
	}
	var callers sync.WaitGroup
	var lt lifetime
	for range 8 {
		callers.Go(func() { lt.Close(s) })
	}
	callers.Wait()
	s.Set("score", 2)
	close(resume)
	select {
	case err := <-finished:
		if !errors.Is(err, failure) || !errors.Is(s.Context().Err(), context.Canceled) {
			t.Fatalf("sync error=%v context=%v", err, s.Context().Err())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sync blocked on close")
	}
	for range 2 {
		if err := s.SyncIfDirty(); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("want one retry, got %d total attempts", calls)
	}
}
