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

package scheduler

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestResultAwaitCancelAndPanic(t *testing.T) {
	res := Async(context.Background(), func(_ context.Context) (int, error) {
		time.Sleep(10 * time.Millisecond)
		return 42, nil
	})

	val, err := res.Await(context.Background())
	if err != nil || val != 42 {
		t.Fatalf("Await() = (%d, %v), want (42, nil)", val, err)
	}

	// Nil function returns ErrNilAsyncFunc.
	nilRes := Async[string](context.Background(), nil)
	if _, err := nilRes.Await(context.Background()); !errors.Is(err, ErrNilAsyncFunc) {
		t.Fatalf("nil Async err = %v, want ErrNilAsyncFunc", err)
	}

	// Panic inside Async is recovered as an error.
	panicRes := Async(context.Background(), func(_ context.Context) (int, error) {
		panic("async kaboom")
	})
	if _, err := panicRes.Await(context.Background()); err == nil || !strings.Contains(err.Error(), "async kaboom") {
		t.Fatalf("panic Async err = %v, want error containing 'async kaboom'", err)
	}

	// Await respects context cancellation.
	slow := Async(context.Background(), func(ctx context.Context) (int, error) {
		select {
		case <-time.After(5 * time.Second):
			return 1, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	})
	waitCtx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	if _, err := slow.Await(waitCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("slow Await err = %v, want DeadlineExceeded", err)
	}
}

func TestResultThenRunsOnOriginatingLaneAndRoutesErrors(t *testing.T) {
	lane := NewLane()
	defer lane.Close()

	errCh := make(chan error, 2)
	ctx := WithScheduler(context.Background(), lane)
	ctx = WithAsyncErrorHandler(ctx, func(err error) {
		errCh <- err
	})

	// Unlocked state owned by lane: mutated from direct tasks and Result.Then.
	total := 0
	done := make(chan struct{})

	Async(ctx, func(_ context.Context) (int, error) {
		time.Sleep(10 * time.Millisecond)
		return 10, nil
	}).Then(func(v int, err error) error {
		if err != nil {
			return err
		}
		total += v
		close(done)
		return nil
	})

	// Concurrent direct lane mutation to prove -race safety with Then.
	for range 20 {
		lane.Schedule(func() {
			total++
		})
	}

	<-done
	gotCh := make(chan int, 1)
	lane.Schedule(func() {
		gotCh <- total
	})
	if got := <-gotCh; got != 30 {
		t.Fatalf("total = %d, want 30", got)
	}

	// Already-completed Result schedules Then onto the originating lane and reports errors.
	wantErr := errors.New("continuation failed")
	ReadyResult(ctx, "ok", nil).Then(func(_ string, _ error) error {
		return wantErr
	})
	select {
	case got := <-errCh:
		if !errors.Is(got, wantErr) {
			t.Fatalf("error handler got %v, want %v", got, wantErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for error handler")
	}

	// Panic inside Then is recovered and routed to error handler.
	ReadyResult(ctx, 1, nil).Then(func(_ int, _ error) error {
		panic("then boom")
	})
	select {
	case got := <-errCh:
		if got == nil || !strings.Contains(got.Error(), "then boom") {
			t.Fatalf("panic error handler got %v, want error containing 'then boom'", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for panic error handler")
	}
}

func TestResultThenMap(t *testing.T) {
	lane := NewLane()
	defer lane.Close()

	ctx := WithScheduler(context.Background(), lane)
	r1 := Async(ctx, func(_ context.Context) (int, error) {
		return 7, nil
	})
	r2 := ThenMap(r1, func(v int) (string, error) {
		return "v=" + strconv.Itoa(v*6), nil
	})

	got, err := r2.Await(context.Background())
	if err != nil || got != "v=42" {
		t.Fatalf("ThenMap Await = (%q, %v), want (\"v=42\", nil)", got, err)
	}

	// Upstream error skips mapper and propagates.
	called := false
	upstreamErr := errors.New("upstream boom")
	rFail := ThenMap(ReadyResult(ctx, 0, upstreamErr), func(_ int) (string, error) {
		called = true
		return "never", nil
	})
	if _, err := rFail.Await(context.Background()); !errors.Is(err, upstreamErr) {
		t.Fatalf("ThenMap error = %v, want %v", err, upstreamErr)
	}
	if called {
		t.Fatal("mapper should not be called on upstream error")
	}
}

type actorRoomState struct {
	name    string
	members map[int]bool
	ticks   int
}

func TestActorLockFreeConcurrencyAndSameLaneReentrancy(t *testing.T) {
	rooms := NewActor(func(key string) *actorRoomState {
		return &actorRoomState{
			name:    key,
			members: make(map[int]bool),
		}
	})
	defer rooms.Close()

	// Concurrent Do/Exec/Post across multiple keys mutating unlocked map under -race.
	var wg sync.WaitGroup
	keys := []string{"room-1", "room-2", "room-3", "room-4"}
	for g := range 16 {
		gid := g
		wg.Add(1)
		go func() {
			defer wg.Done()
			key := keys[gid%len(keys)]
			for i := range 25 {
				memberID := gid*100 + i
				if err := rooms.Exec(context.Background(), key, func(st *actorRoomState) error {
					st.members[memberID] = true
					return nil
				}); err != nil {
					t.Errorf("Exec failed: %v", err)
				}
				_ = rooms.Post(key, func(st *actorRoomState) {
					st.ticks++
				})
			}
		}()
	}
	wg.Wait()

	for _, key := range keys {
		count, err := Do(context.Background(), rooms, key, func(st *actorRoomState) (int, error) {
			if st.name != key {
				return 0, errors.New("wrong room state")
			}
			return len(st.members), nil
		})
		if err != nil {
			t.Fatalf("Do(%s) failed: %v", key, err)
		}
		if count != 100 {
			t.Fatalf("room %s members = %d, want 100", key, count)
		}
	}

	// Same-lane re-entrancy must run inline instead of deadlocking.
	sameLaneCtx := WithScheduler(context.Background(), rooms.Lane("room-1"))
	res, err := Do(sameLaneCtx, rooms, "room-1", func(st *actorRoomState) (int, error) {
		return Do(sameLaneCtx, rooms, "room-1", func(inner *actorRoomState) (int, error) {
			return len(inner.members), nil
		})
	})
	if err != nil || res != 100 {
		t.Fatalf("same-lane nested Do = (%d, %v), want (100, nil)", res, err)
	}

	// Delete removes entity state cleanly on its serial lane.
	if err := rooms.Delete("room-1"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	countAfterDelete, err := Do(context.Background(), rooms, "room-1", func(st *actorRoomState) (int, error) {
		return len(st.members), nil
	})
	if err != nil || countAfterDelete != 0 {
		t.Fatalf("after Delete members = (%d, %v), want (0, nil)", countAfterDelete, err)
	}
}
