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
	"runtime/debug"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano/internal/log"
)

var nextLaneSeq atomic.Uint64

// Lane is a dedicated, panic-safe, single-goroutine serial execution lane.
// Tasks scheduled on a Lane always execute strictly in FIFO order, allowing
// component or entity state owned by the Lane to remain lock-free while
// running concurrently with other lanes and the global scheduler.
//
// Lane implements both Scheduler and IdentifiedScheduler.
type Lane struct {
	id     string
	mu     sync.Mutex
	cond   *sync.Cond
	tasks  []Task
	closed bool
	done   chan struct{}
}

// NewLane starts and returns a new dedicated serial execution Lane.
// Call Close to drain all queued tasks and stop the worker goroutine.
func NewLane() *Lane {
	l := &Lane{
		id:   "lane:" + strconv.FormatUint(nextLaneSeq.Add(1), 10),
		done: make(chan struct{}),
	}
	l.cond = sync.NewCond(&l.mu)
	go l.run()
	return l
}

// LaneID implements IdentifiedScheduler.
func (l *Lane) LaneID() string {
	if l == nil {
		return ""
	}
	return l.id
}

// Schedule enqueues task to run sequentially on the Lane.
// If task is nil or the Lane has been closed, Schedule is a no-op.
func (l *Lane) Schedule(task Task) {
	if task == nil {
		return
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.tasks = append(l.tasks, task)
	l.cond.Signal()
	l.mu.Unlock()
}

// After schedules fn to execute once on this Lane after duration d.
// Because fn is dispatched back onto the Lane when the timer fires, it can
// safely mutate Lane-owned state without additional locks.
func (l *Lane) After(d time.Duration, fn func()) *Timer {
	if fn == nil {
		return After(d, func() {})
	}
	return After(d, func() {
		l.Schedule(fn)
	})
}

// Every schedules fn to execute repeatedly on this Lane every interval.
// Because fn is dispatched back onto the Lane on each tick, it can safely
// mutate Lane-owned state without additional locks.
func (l *Lane) Every(interval time.Duration, fn func()) *Timer {
	if fn == nil {
		return Every(interval, func() {})
	}
	return Every(interval, func() {
		l.Schedule(fn)
	})
}

// QueueLen returns the number of tasks currently buffered in the Lane.
func (l *Lane) QueueLen() int {
	l.mu.Lock()
	n := len(l.tasks)
	l.mu.Unlock()
	return n
}

// Closed reports whether Close has been called on the Lane.
func (l *Lane) Closed() bool {
	l.mu.Lock()
	c := l.closed
	l.mu.Unlock()
	return c
}

// Close stops accepting new tasks and blocks until all previously scheduled
// tasks have finished executing. Calling Close more than once is safe.
func (l *Lane) Close() {
	l.mu.Lock()
	if !l.closed {
		l.closed = true
		l.cond.Broadcast()
	}
	l.mu.Unlock()
	<-l.done
}

func (l *Lane) run() {
	defer close(l.done)

	for {
		l.mu.Lock()
		for len(l.tasks) == 0 && !l.closed {
			l.cond.Wait()
		}
		if len(l.tasks) == 0 && l.closed {
			l.mu.Unlock()
			return
		}
		task := l.tasks[0]
		l.tasks[0] = nil
		l.tasks = l.tasks[1:]
		if len(l.tasks) == 0 && cap(l.tasks) > 64 {
			l.tasks = nil
		}
		l.mu.Unlock()

		l.execSafe(task)
	}
}

func (l *Lane) execSafe(task Task) {
	defer func() {
		if r := recover(); r != nil {
			log.Println(fmt.Sprintf("Lane task panicked: %+v\n%s", r, debug.Stack()))
		}
	}()
	task()
}
