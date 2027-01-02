package scheduler

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestActorTimerCancellationAndDrain(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	type room struct{ once, periodic, stopped int }
	a := NewActor(func(string) *room { return &room{} })
	defer a.Close()
	after := a.After("a", time.Second, func(r *room) { r.once++ })
	every := a.Every("a", time.Second, func(r *room) { r.periodic++ })
	stopped := a.After("a", time.Second, func(r *room) { r.stopped++ })
	defer func() {
		after.Stop()
		every.Stop()
		stopped.Stop()
		cron()
	}()
	// Drive cron synchronously with due timers, not wall-clock sleeps.
	for _, timer := range []*Timer{after, every, stopped} {
		timer.createAt = time.Now().Add(-time.Minute).UnixNano()
	}
	stopped.Stop()
	cron()
	cron()
	every.Stop()
	cron()
	get := func() room {
		t.Helper()
		r, err := Do(ctx, a, "a", func(r *room) (room, error) { return *r, nil })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := get(); r != (room{once: 1, periodic: 2}) {
		t.Fatalf("unexpected timer state: %+v", r)
	}
	if err := a.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if r := get(); r != (room{}) {
		t.Fatal("deleted state survived")
	}
	var order []int
	for i := range 10 {
		if err := a.Post("a", func(*room) { order = append(order, i) }); err != nil {
			t.Fatal(err)
		}
	}
	a.Close()
	if !slices.Equal(order, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}) || a.ActiveKeys() != 0 {
		t.Fatalf("incomplete drain: %v, active=%d", order, a.ActiveKeys())
	}
	if err := a.Exec(ctx, "a", func(*room) error { return nil }); !errors.Is(err, ErrKeyedQueueClosed) {
		t.Fatalf("closed actor: %v", err)
	}
}

func TestResultErrorsAfterRestart(t *testing.T) {
	for range 2 {
		func() {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			done := make(chan struct{})
			go func() { Run(); close(done) }()
			defer func() {
				Close()
				select {
				case <-done:
				case <-ctx.Done():
					t.Error("scheduler did not exit")
				}
			}()
			failed := errors.New("request failed")
			ready := ReadyResult(ctx, 1, failed)
			select {
			case <-ready.Done():
			default:
				t.Fatal("ready result is pending")
			}
			mapped := ThenMap(ready, func(int) (string, error) {
				t.Error("mapped a failure")
				return "", nil
			})
			if v, err := mapped.Await(ctx); !errors.Is(err, failed) || v != "" {
				t.Fatalf("lost failure: %q %v", v, err)
			}
			if _, err := ThenMap[int, string](ReadyResult(ctx, 2, nil), nil).Await(ctx); !errors.Is(err, ErrNilAsyncFunc) {
				t.Fatalf("missing transform: %v", err)
			}
			if _, err := ThenMap[int, string](nil, nil).Await(ctx); !errors.Is(err, ErrNilAsyncFunc) {
				t.Fatalf("missing result: %v", err)
			}
		}()
	}
}

func TestLaneDrainAndCanceledActorSubmission(t *testing.T) {
	lane := NewLane()
	entered, unblock := make(chan struct{}), make(chan struct{})
	lane.Schedule(func() { close(entered); <-unblock })
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(unblock)
		lane.Close()
		t.Fatal("worker stalled")
	}
	var ran int
	lane.Schedule(func() { ran++ })
	depth := lane.QueueLen()
	close(unblock)
	lane.Close()
	if depth != 1 || lane.QueueLen() != 0 || ran != 1 {
		t.Fatalf("queue depth %d -> %d, executed %d", depth, lane.QueueLen(), ran)
	}

	actor := NewActor(func(key int) int { return key })
	defer actor.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if v, err := Do(ctx, actor, 42, func(n int) (int, error) {
		t.Error("ran a pre-canceled operation")
		return n, nil
	}); !errors.Is(err, context.Canceled) || v != 0 || actor.ActiveKeys() != 0 {
		t.Fatalf("canceled submit: value=%d error=%v active=%d", v, err, actor.ActiveKeys())
	}
}
