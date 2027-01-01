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
	"fmt"
	"runtime/debug"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano/internal/log"
)

var nextKeyedQueueSeq atomic.Uint64

// ErrKeyedQueueClosed is returned when submitting work to a closed KeyedQueue.
var ErrKeyedQueueClosed = errors.New("scheduler: keyed queue is closed")

type keyedTask struct {
	ctx       context.Context
	fn        func()
	done      chan struct{}
	trackDone bool
	cancelled atomic.Bool
}

var keyedTaskPool = sync.Pool{
	New: func() any {
		return &keyedTask{
			done: make(chan struct{}, 1),
		}
	},
}

type keyLane struct {
	tasks []*keyedTask
}

var keyLanePool = sync.Pool{
	New: func() any {
		return &keyLane{
			tasks: make([]*keyedTask, 0, 8),
		}
	},
}

// KeyedQueue executes tasks sequentially per key while allowing tasks with
// distinct keys to run concurrently. Idle per-key workers exit and are reclaimed
// automatically once their queue drains.
//
// KeyedQueue is useful for preventing concurrent re-entrancy per UID, session
// ID, or room ID when running handlers on a LocalScheduler or offloading async
// I/O to worker goroutines.
type KeyedQueue[K comparable] struct {
	id     string
	mu     sync.Mutex
	closed bool
	lanes  map[K]*keyLane
	wg     sync.WaitGroup
}

// NewKeyedQueue creates an empty KeyedQueue.
func NewKeyedQueue[K comparable]() *KeyedQueue[K] {
	return &KeyedQueue[K]{
		id:    "keyed:" + strconv.FormatUint(nextKeyedQueueSeq.Add(1), 10),
		lanes: make(map[K]*keyLane),
	}
}

// Enqueue schedules fn to run asynchronously on the serial lane for key.
// It returns ErrKeyedQueueClosed if the queue has been closed.
func (q *KeyedQueue[K]) Enqueue(key K, fn func()) error {
	if fn == nil {
		return nil
	}
	_, err := q.push(context.Background(), key, fn, false)
	return err
}

// Submit schedules fn on the serial lane for key and blocks until fn finishes
// or ctx is canceled. If ctx expires before fn begins running, fn is skipped.
func (q *KeyedQueue[K]) Submit(ctx context.Context, key K, fn func()) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if fn == nil {
		return nil
	}

	task, err := q.push(ctx, key, fn, true)
	if err != nil {
		return err
	}

	select {
	case <-task.done:
		task.ctx = nil
		task.fn = nil
		task.trackDone = false
		keyedTaskPool.Put(task)
		return nil
	case <-ctx.Done():
		task.cancelled.Store(true)
		return ctx.Err()
	}
}

func (q *KeyedQueue[K]) push(ctx context.Context, key K, fn func(), trackDone bool) (*keyedTask, error) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return nil, ErrKeyedQueueClosed
	}

	task := keyedTaskPool.Get().(*keyedTask)
	task.ctx = ctx
	task.fn = fn
	task.trackDone = trackDone
	task.cancelled.Store(false)

	lane, exists := q.lanes[key]
	if !exists {
		lane = keyLanePool.Get().(*keyLane)
		lane.tasks = lane.tasks[:0]
		q.lanes[key] = lane
		q.wg.Add(1)
		go q.runLane(key, lane)
	}
	lane.tasks = append(lane.tasks, task)
	q.mu.Unlock()

	return task, nil
}

func (q *KeyedQueue[K]) runLane(key K, lane *keyLane) {
	defer q.wg.Done()

	for {
		q.mu.Lock()
		if len(lane.tasks) == 0 {
			delete(q.lanes, key)
			q.mu.Unlock()
			lane.tasks = lane.tasks[:0]
			if cap(lane.tasks) <= 256 {
				keyLanePool.Put(lane)
			}
			return
		}
		task := lane.tasks[0]
		lane.tasks[0] = nil
		lane.tasks = lane.tasks[1:]
		if len(lane.tasks) == 0 && cap(lane.tasks) <= 256 {
			lane.tasks = lane.tasks[:0]
		}
		q.mu.Unlock()

		if !task.cancelled.Load() && task.ctx.Err() == nil {
			q.execSafe(key, task.fn)
		}
		if task.trackDone {
			task.done <- struct{}{}
		} else {
			task.ctx = nil
			task.fn = nil
			keyedTaskPool.Put(task)
		}
	}
}

func (q *KeyedQueue[K]) execSafe(key K, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Println(fmt.Sprintf("KeyedQueue[%v] task panicked: %+v\n%s", key, r, debug.Stack()))
		}
	}()
	fn()
}

// ActiveKeys returns the number of keys that currently have an active worker
// lane.
func (q *KeyedQueue[K]) ActiveKeys() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.lanes)
}

// KeyedLane adapts a specific key of a KeyedQueue to Scheduler and
// IdentifiedScheduler.
type KeyedLane[K comparable] struct {
	queue *KeyedQueue[K]
	key   K
}

// LaneID implements IdentifiedScheduler.
func (l KeyedLane[K]) LaneID() string {
	if l.queue == nil {
		return ""
	}
	if s, ok := any(l.key).(string); ok {
		return l.queue.id + ":" + s
	}
	return fmt.Sprintf("%s:%v", l.queue.id, l.key)
}

// Schedule implements Scheduler by enqueueing task on the serial lane for the
// bound key.
func (l KeyedLane[K]) Schedule(task Task) {
	if l.queue == nil || task == nil {
		return
	}
	_ = l.queue.Enqueue(l.key, task)
}

// Lane returns an IdentifiedScheduler bound to key's serial lane.
func (q *KeyedQueue[K]) Lane(key K) KeyedLane[K] {
	return KeyedLane[K]{queue: q, key: key}
}

// After schedules fn to run once on key's serial lane after duration d.
// Because fn executes on key's lane, it can safely mutate entity state owned
// by key without manual locking.
func (q *KeyedQueue[K]) After(key K, d time.Duration, fn func()) *Timer {
	if fn == nil {
		return After(d, func() {})
	}
	return After(d, func() {
		_ = q.Enqueue(key, fn)
	})
}

// Every schedules fn to run repeatedly on key's serial lane every interval.
// Because fn executes on key's lane, it can safely mutate entity state owned
// by key without manual locking.
func (q *KeyedQueue[K]) Every(key K, interval time.Duration, fn func()) *Timer {
	if fn == nil {
		return Every(interval, func() {})
	}
	return Every(interval, func() {
		_ = q.Enqueue(key, fn)
	})
}

// Close rejects new tasks and waits for all previously enqueued tasks to drain.
// Calling Close more than once is safe.
func (q *KeyedQueue[K]) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.wg.Wait()
}
