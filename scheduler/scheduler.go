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

// Package scheduler executes message handler tasks and periodic timers
// sequentially on Nano's main logic goroutine, and defines the Scheduler
// extension point for custom per-component scheduling.
package scheduler

import (
	"fmt"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano/internal/log"
)

// Scheduler dispatches tasks onto a custom execution lane instead of the
// global scheduler.
type Scheduler interface {
	Schedule(Task)
}

// Task represents a unit of work executed by the scheduler.
type Task func()

var (
	chDie          = make(chan struct{})
	chExit         = make(chan struct{})
	chTasks        = make(chan Task, 1<<8)
	started        int32
	closed         int32
	timerPrecision atomic.Int64
)

func init() {
	timerPrecision.Store(int64(time.Second))
}

// SetTimerPrecision configures the tick precision for the global scheduler
// timer loop. It panics if d is less than time.Millisecond.
func SetTimerPrecision(d time.Duration) {
	if d < time.Millisecond {
		panic("scheduler: timer precision cannot be less than 1ms")
	}
	timerPrecision.Store(int64(d))
}

// TimerPrecision returns the configured global scheduler timer tick precision.
func TimerPrecision() time.Duration {
	return time.Duration(timerPrecision.Load())
}

func try(f func()) {
	defer func() {
		if err := recover(); err != nil {
			log.Println(fmt.Sprintf("Handle message panic: %+v\n%s", err, debug.Stack()))
		}
	}()
	f()
}

// Run starts the global scheduler loop, driving both queued tasks and
// registered timers until Close is called. Subsequent calls to Run are no-ops.
func Run() {
	if atomic.AddInt32(&started, 1) != 1 {
		return
	}

	ticker := time.NewTicker(TimerPrecision())
	defer func() {
		ticker.Stop()
		close(chExit)
	}()

	for {
		select {
		case <-ticker.C:
			cron()

		case f := <-chTasks:
			try(f)

		case <-chDie:
			return
		}
	}
}

// Close stops the global scheduler loop and waits for it to exit.
// Calling Close more than once is a no-op.
func Close() {
	if atomic.AddInt32(&closed, 1) != 1 {
		return
	}
	close(chDie)
	<-chExit
	log.Println("Scheduler stopped")
}

// Post enqueues task to be executed sequentially on the main scheduler
// goroutine. If the scheduler has already been closed, Post is a non-blocking
// no-op.
func Post(task Task) {
	if task == nil {
		return
	}
	select {
	case chTasks <- task:
	case <-chDie:
	}
}

// QueueLen returns the number of tasks currently queued in the global
// scheduler channel.
func QueueLen() int {
	return len(chTasks)
}
