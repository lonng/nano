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
	"fmt"
	"math"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano/internal/log"
)

const infinite = -1

var timerManager = &struct {
	incrementID int64
	timers      map[int64]*Timer

	muClosingTimer sync.Mutex
	closingTimer   []int64
	muCreatedTimer sync.Mutex
	createdTimer   []*Timer
}{
	timers: make(map[int64]*Timer),
}

type (
	// TimerFunc is invoked on the main logic goroutine whenever a Timer fires.
	TimerFunc func()

	// TimerCondition decides whether a conditional Timer should fire at now.
	TimerCondition interface {
		Check(now time.Time) bool
	}

	// Timer represents a scheduled callback driven by the global scheduler.
	Timer struct {
		id        int64
		fn        TimerFunc
		createAt  int64
		interval  time.Duration
		condition TimerCondition
		elapse    int64
		closed    int32
		counter   int
	}
)

// ID returns the unique identifier of the timer.
func (t *Timer) ID() int64 {
	return t.id
}

// Stop cancels the timer so its callback will not be invoked again.
// Stop is safe for concurrent use and may be called multiple times.
func (t *Timer) Stop() {
	atomic.StoreInt32(&t.closed, 1)
}

func (t *Timer) isClosed() bool {
	return atomic.LoadInt32(&t.closed) != 0
}

func safecall(fn TimerFunc) {
	defer func() {
		if err := recover(); err != nil {
			log.Println(fmt.Sprintf("Handle timer panic: %+v\n%s", err, debug.Stack()))
		}
	}()

	fn()
}

func cron() {
	timerManager.muCreatedTimer.Lock()
	if len(timerManager.createdTimer) > 0 {
		for _, t := range timerManager.createdTimer {
			timerManager.timers[t.id] = t
		}
		timerManager.createdTimer = timerManager.createdTimer[:0]
	}
	timerManager.muCreatedTimer.Unlock()

	if len(timerManager.timers) == 0 {
		return
	}

	now := time.Now()
	unn := now.UnixNano()
	for _, t := range timerManager.timers {
		if t.isClosed() {
			timerManager.muClosingTimer.Lock()
			timerManager.closingTimer = append(timerManager.closingTimer, t.id)
			timerManager.muClosingTimer.Unlock()
			continue
		}

		if t.counter == infinite || t.counter > 0 {
			if t.condition != nil {
				if t.condition.Check(now) {
					safecall(t.fn)
				}
				continue
			}

			if t.createAt+t.elapse <= unn {
				safecall(t.fn)
				t.elapse += int64(t.interval)

				if t.counter != infinite && t.counter > 0 {
					t.counter--
				}
			}
		}

		if t.counter == 0 || t.isClosed() {
			timerManager.muClosingTimer.Lock()
			timerManager.closingTimer = append(timerManager.closingTimer, t.id)
			timerManager.muClosingTimer.Unlock()
		}
	}

	timerManager.muClosingTimer.Lock()
	if len(timerManager.closingTimer) > 0 {
		for _, id := range timerManager.closingTimer {
			delete(timerManager.timers, id)
		}
		timerManager.closingTimer = timerManager.closingTimer[:0]
	}
	timerManager.muClosingTimer.Unlock()
}

func newTimer(interval time.Duration, count int, condition TimerCondition, fn TimerFunc) *Timer {
	if fn == nil {
		panic("nano/timer: nil timer function")
	}
	if interval <= 0 {
		panic("nano/timer: non-positive interval")
	}

	t := &Timer{
		id:        atomic.AddInt64(&timerManager.incrementID, 1),
		fn:        fn,
		createAt:  time.Now().UnixNano(),
		interval:  interval,
		condition: condition,
		elapse:    int64(interval),
		counter:   count,
	}

	timerManager.muCreatedTimer.Lock()
	timerManager.createdTimer = append(timerManager.createdTimer, t)
	timerManager.muCreatedTimer.Unlock()
	return t
}

// NewTimer creates a repeating Timer that invokes fn every interval until Stop
// is called. It panics if fn is nil or interval is non-positive.
func NewTimer(interval time.Duration, fn TimerFunc) *Timer {
	return newTimer(interval, infinite, nil, fn)
}

// NewCountTimer creates a Timer that invokes fn every interval up to count
// times, after which it stops automatically. It panics if fn is nil or interval
// is non-positive.
func NewCountTimer(interval time.Duration, count int, fn TimerFunc) *Timer {
	return newTimer(interval, count, nil, fn)
}

// NewAfterTimer creates a one-shot Timer that invokes fn once after duration.
// It panics if fn is nil or duration is non-positive.
func NewAfterTimer(duration time.Duration, fn TimerFunc) *Timer {
	return newTimer(duration, 1, nil, fn)
}

// NewCondTimer creates a Timer that invokes fn whenever condition.Check returns
// true on a scheduler tick, until Stop is called. It panics if condition or fn
// is nil.
func NewCondTimer(condition TimerCondition, fn TimerFunc) *Timer {
	if condition == nil {
		panic("nano/timer: nil condition")
	}
	return newTimer(time.Duration(math.MaxInt64), infinite, condition, fn)
}
