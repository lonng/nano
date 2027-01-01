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
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLaneFIFOAndSerialIsolation(t *testing.T) {
	lane := NewLane()
	defer lane.Close()

	if lane.LaneID() == "" {
		t.Fatal("expected non-empty LaneID")
	}
	if LaneID(lane) != lane.LaneID() {
		t.Fatalf("LaneID(lane) = %q, want %q", LaneID(lane), lane.LaneID())
	}

	// Single producer FIFO order.
	const n = 200
	order := make([]int, 0, n)
	done := make(chan struct{})
	for i := range n {
		idx := i
		lane.Schedule(func() {
			order = append(order, idx)
			if len(order) == n {
				close(done)
			}
		})
	}
	<-done
	for i := range n {
		if order[i] != i {
			t.Fatalf("FIFO mismatch at %d: got %d", i, order[i])
		}
	}

	// Concurrent producers mutating unlocked state safely under -race.
	var (
		wg        sync.WaitGroup
		unlocked  int
		producers = 8
		perProd   = 100
	)
	for range producers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range perProd {
				lane.Schedule(func() {
					unlocked++
				})
			}
		}()
	}
	wg.Wait()

	// Drain via a final barrier task.
	barrier := make(chan int, 1)
	lane.Schedule(func() {
		barrier <- unlocked
	})
	if got := <-barrier; got != producers*perProd {
		t.Fatalf("unlocked = %d, want %d", got, producers*perProd)
	}
}

func TestLanePanicRecovery(t *testing.T) {
	lane := NewLane()
	defer lane.Close()

	lane.Schedule(func() {
		panic("boom")
	})

	done := make(chan bool, 1)
	lane.Schedule(func() {
		done <- true
	})

	select {
	case ok := <-done:
		if !ok {
			t.Fatal("expected subsequent task to execute")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for task after panic")
	}
}

func TestLaneCloseDrainsAndRejectsNew(t *testing.T) {
	lane := NewLane()

	var ran atomic.Int32
	for range 20 {
		lane.Schedule(func() {
			time.Sleep(1 * time.Millisecond)
			ran.Add(1)
		})
	}

	lane.Close()
	lane.Close() // idempotent

	if !lane.Closed() {
		t.Fatal("expected Closed() == true")
	}
	if got := ran.Load(); got != 20 {
		t.Fatalf("ran = %d, want 20", got)
	}

	// Scheduling after Close must be a no-op.
	lane.Schedule(func() {
		ran.Add(1)
	})
	if got := ran.Load(); got != 20 {
		t.Fatalf("ran after Close = %d, want 20", got)
	}
}

func TestLaneTimersRunOnLane(t *testing.T) {
	oldPrecision := TimerPrecision()
	t.Cleanup(func() {
		Close()
		cron() // flush any stopped timers before subsequent timer unit tests
		SetTimerPrecision(oldPrecision)
	})
	SetTimerPrecision(5 * time.Millisecond)
	go Run()

	lane := NewLane()
	defer lane.Close()

	// Mutate unlocked state from both Schedule and Lane timers under -race.
	unlocked := 0
	afterDone := make(chan struct{})
	lane.After(15*time.Millisecond, func() {
		unlocked += 10
		close(afterDone)
	})

	ticks := 0
	everyDone := make(chan struct{})
	var everyTimer *Timer
	everyTimer = lane.Every(10*time.Millisecond, func() {
		unlocked++
		ticks++
		if ticks == 3 {
			everyTimer.Stop()
			close(everyDone)
		}
	})

	for range 10 {
		lane.Schedule(func() {
			unlocked++
		})
	}

	select {
	case <-afterDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for lane.After")
	}
	select {
	case <-everyDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for lane.Every")
	}

	valCh := make(chan int, 1)
	lane.Schedule(func() {
		valCh <- unlocked
	})
	if got := <-valCh; got < 23 {
		t.Fatalf("unlocked = %d, want >= 23", got)
	}
}

func TestGlobalSchedulerRestartable(t *testing.T) {
	t.Cleanup(Close)
	for cycle := range 2 {
		runDone := make(chan struct{})
		go func() {
			Run()
			close(runDone)
		}()

		executed := make(chan int, 1)
		Post(func() {
			executed <- cycle
		})

		select {
		case got := <-executed:
			if got != cycle {
				t.Fatalf("cycle %d: got %d", cycle, got)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("cycle %d: timed out waiting for global scheduler", cycle)
		}

		Close()
		select {
		case <-runDone:
		case <-time.After(2 * time.Second):
			t.Fatalf("cycle %d: Run() did not exit after Close()", cycle)
		}
	}
}
