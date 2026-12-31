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

type alwaysTrueCondition struct{}

func (alwaysTrueCondition) Check(time.Time) bool { return true }

func TestNewTimer(t *testing.T) {
	exists := struct {
		timers        int
		createdTimers int
		closingTimers int
	}{
		timers:        len(timerManager.timers),
		createdTimers: len(timerManager.createdTimer),
		closingTimers: len(timerManager.closingTimer),
	}

	const tc = 1000
	var counter int64
	timers := make([]*Timer, 0, tc)
	for range tc {
		timers = append(timers, NewTimer(1*time.Millisecond, func() {
			atomic.AddInt64(&counter, 1)
		}))
	}

	<-time.After(5 * time.Millisecond)
	cron()
	cron()
	if got := atomic.LoadInt64(&counter); got != tc*2 {
		t.Fatalf("expected %d invocations, got %d", tc*2, got)
	}

	if len(timerManager.timers) != exists.timers+tc {
		t.Fatalf("expected %d active timers, got %d", exists.timers+tc, len(timerManager.timers))
	}

	if len(timerManager.createdTimer) != exists.createdTimers {
		t.Fatalf("expected %d pending created timers, got %d", exists.createdTimers, len(timerManager.createdTimer))
	}

	if len(timerManager.closingTimer) != exists.closingTimers {
		t.Fatalf("expected %d pending closing timers, got %d", exists.closingTimers, len(timerManager.closingTimer))
	}

	// Clean up timers created by this test.
	for _, tm := range timers {
		tm.Stop()
	}
	cron()
	if len(timerManager.timers) != exists.timers {
		t.Fatalf("expected %d active timers after Stop, got %d", exists.timers, len(timerManager.timers))
	}
}

func TestNewAfterTimer(t *testing.T) {
	exists := struct {
		timers        int
		createdTimers int
		closingTimers int
	}{
		timers:        len(timerManager.timers),
		createdTimers: len(timerManager.createdTimer),
		closingTimers: len(timerManager.closingTimer),
	}

	const tc = 1000
	var counter int64
	for range tc {
		NewAfterTimer(1*time.Millisecond, func() {
			atomic.AddInt64(&counter, 1)
		})
	}

	<-time.After(5 * time.Millisecond)
	cron()
	if got := atomic.LoadInt64(&counter); got != tc {
		t.Fatalf("expected %d invocations, got %d", tc, got)
	}

	if len(timerManager.timers) != exists.timers {
		t.Fatalf("expected %d active timers, got %d", exists.timers, len(timerManager.timers))
	}

	if len(timerManager.createdTimer) != exists.createdTimers {
		t.Fatalf("expected %d pending created timers, got %d", exists.createdTimers, len(timerManager.createdTimer))
	}

	if len(timerManager.closingTimer) != exists.closingTimers {
		t.Fatalf("expected %d pending closing timers, got %d", exists.closingTimers, len(timerManager.closingTimer))
	}
}

func TestCondTimerAndConcurrentStop(t *testing.T) {
	var hits atomic.Int64
	tm := NewCondTimer(alwaysTrueCondition{}, func() {
		hits.Add(1)
	})

	cron()
	if hits.Load() != 1 {
		t.Fatalf("expected 1 hit, got %d", hits.Load())
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		tm.Stop()
	}()
	go func() {
		defer wg.Done()
		tm.Stop()
	}()
	wg.Wait()

	before := hits.Load()
	cron()
	if hits.Load() != before {
		t.Fatalf("stopped timer fired again: before=%d after=%d", before, hits.Load())
	}
}
