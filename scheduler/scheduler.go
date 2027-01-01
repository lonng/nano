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
// sequentially on Nano's main logic goroutine, and provides dedicated serial
// Lanes, per-key KeyedQueues, typed lock-free Actor state containers, and
// generic Result futures for race-free concurrent programming.
package scheduler

import (
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano/internal/log"
)

// GlobalLaneID identifies Nano's default single-goroutine main logic lane.
const GlobalLaneID = "global"

// Task represents a unit of work executed by a Scheduler.
type Task func()

// Scheduler dispatches tasks onto a specific execution domain (Nano's global
// main logic goroutine, a dedicated Lane, a KeyedQueue entity lane, or a
// concurrent executor).
type Scheduler interface {
	Schedule(Task)
}

// IdentifiedScheduler is implemented by single-lane serial Schedulers that
// expose a stable lane identifier. Cluster dispatch uses LaneID to detect
// same-lane re-entrancy during location-transparent local calls and prevent
// self-deadlocks.
type IdentifiedScheduler interface {
	Scheduler
	LaneID() string
}

// SchedulerFunc adapts a plain function to the Scheduler interface.
type SchedulerFunc func(Task)

// Schedule invokes f(task).
func (f SchedulerFunc) Schedule(task Task) {
	if f == nil || task == nil {
		return
	}
	f(task)
}

type globalScheduler struct{}

func (globalScheduler) Schedule(task Task) { Post(task) }
func (globalScheduler) LaneID() string     { return GlobalLaneID }

// Global returns the IdentifiedScheduler targeting Nano's global main logic
// goroutine.
func Global() IdentifiedScheduler {
	return globalScheduler{}
}

type concurrentScheduler struct{}

func (concurrentScheduler) Schedule(task Task) {
	if task == nil {
		return
	}
	go try(task)
}

// Concurrent returns a Scheduler that runs every task in its own
// panic-recovered goroutine. Suitable for stateless I/O-bound components.
func Concurrent() Scheduler {
	return concurrentScheduler{}
}

// LaneID returns the serial lane identifier of s, or "" if s is not a
// single-lane serial scheduler (for example, Concurrent()).
func LaneID(s Scheduler) string {
	if id, ok := s.(IdentifiedScheduler); ok {
		return id.LaneID()
	}
	return ""
}

type engineState struct {
	mu      sync.Mutex
	running bool
	chDie   chan struct{}
	chExit  chan struct{}
	chTasks chan Task
}

var (
	globalEngine = &engineState{
		chTasks: make(chan Task, 1<<8),
	}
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
// registered timers until Close is called. Calling Run while already running
// is a no-op; calling Run again after Close restarts the loop cleanly.
func Run() {
	globalEngine.mu.Lock()
	if globalEngine.running {
		globalEngine.mu.Unlock()
		return
	}
	chDie := make(chan struct{})
	chExit := make(chan struct{})
	chTasks := globalEngine.chTasks
	globalEngine.chDie = chDie
	globalEngine.chExit = chExit
	globalEngine.running = true
	globalEngine.mu.Unlock()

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
// Calling Close when not running or more than once is a no-op.
func Close() {
	globalEngine.mu.Lock()
	if !globalEngine.running {
		globalEngine.mu.Unlock()
		return
	}
	chDie := globalEngine.chDie
	chExit := globalEngine.chExit
	globalEngine.running = false
	globalEngine.chDie = nil
	globalEngine.chExit = nil
	globalEngine.mu.Unlock()

	close(chDie)
	<-chExit
	log.Println("Scheduler stopped")
}

// Post enqueues task to be executed sequentially on the main scheduler
// goroutine. If the scheduler stops while Post is waiting, Post returns
// without blocking indefinitely.
func Post(task Task) {
	if task == nil {
		return
	}
	globalEngine.mu.Lock()
	chTasks := globalEngine.chTasks
	chDie := globalEngine.chDie
	globalEngine.mu.Unlock()

	if chDie == nil {
		select {
		case chTasks <- task:
		default:
			chTasks <- task
		}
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
	return len(globalEngine.chTasks)
}
