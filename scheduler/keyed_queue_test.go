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
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestKeyedQueueSerialPerKeyAndParallelAcrossKeys(t *testing.T) {
	q := NewKeyedQueue[int64]()
	defer q.Close()

	// Tasks for the same key run strictly in FIFO order without overlap.
	const n = 50
	var order []int
	var running atomic.Int32
	for i := range n {
		idx := i
		if err := q.Enqueue(100, func() {
			if cur := running.Add(1); cur != 1 {
				t.Errorf("concurrent execution on same key: %d", cur)
			}
			order = append(order, idx)
			running.Add(-1)
		}); err != nil {
			t.Fatalf("Enqueue failed: %v", err)
		}
	}
	if err := q.Submit(context.Background(), 100, func() {}); err != nil {
		t.Fatalf("barrier Submit failed: %v", err)
	}
	if len(order) != n {
		t.Fatalf("executed %d tasks, want %d", len(order), n)
	}
	for i, got := range order {
		if got != i {
			t.Fatalf("FIFO order violated at %d: got %d", i, got)
		}
	}

	// Distinct keys execute concurrently.
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	for _, k := range []int64{1, 2} {
		go func(key int64) {
			defer wg.Done()
			_ = q.Submit(context.Background(), key, func() {
				started <- struct{}{}
				<-release
			})
		}(k)
	}

	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("distinct keys did not run concurrently")
		}
	}
	close(release)
	wg.Wait()
}

func TestKeyedQueuePanicRecoveryTimeoutAndReclaim(t *testing.T) {
	q := NewKeyedQueue[string]()

	// Panic in one task does not stall subsequent tasks for the same key.
	if err := q.Submit(context.Background(), "room-1", func() {
		panic("boom")
	}); err != nil {
		t.Fatalf("Submit panicked task failed: %v", err)
	}

	ran := false
	if err := q.Submit(context.Background(), "room-1", func() {
		ran = true
	}); err != nil {
		t.Fatalf("Submit after panic failed: %v", err)
	}
	if !ran {
		t.Fatal("expected subsequent task after panic to execute")
	}

	// Context cancellation skips queued work that has not started yet.
	block := make(chan struct{})
	if err := q.Enqueue("room-2", func() { <-block }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	var skippedRan atomic.Bool
	err := q.Submit(ctx, "room-2", func() {
		skippedRan.Store(true)
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	close(block)

	// Close drains remaining tasks and reclaims all idle lanes.
	q.Close()
	if skippedRan.Load() {
		t.Fatal("expected canceled queued task to be skipped")
	}
	if got := q.ActiveKeys(); got != 0 {
		t.Fatalf("ActiveKeys() after Close = %d, want 0", got)
	}
	if err := q.Submit(context.Background(), "room-3", func() {}); !errors.Is(err, ErrKeyedQueueClosed) {
		t.Fatalf("expected ErrKeyedQueueClosed after Close, got %v", err)
	}
}
