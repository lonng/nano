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
	"sync"
	"time"
)

// Actor manages a keyed collection of domain entities (such as rooms, matches,
// or guilds) so every access to an entity's state S executes strictly on that
// entity's serial lane inside a managed KeyedQueue[K].
//
// Because callers never hold a raw reference to S outside Do/Exec/Post, shared
// entity state stays lock-free and race-free by construction while distinct
// entities scale across CPU cores.
type Actor[K comparable, S any] struct {
	queue   *KeyedQueue[K]
	factory func(key K) S

	mu     sync.Mutex
	states map[K]S
}

// NewActor creates an Actor that lazily initializes per-key entity state using
// factory (which may be nil to start from the zero value of S).
// Call Close during component shutdown to drain all pending entity tasks.
func NewActor[K comparable, S any](factory func(key K) S) *Actor[K, S] {
	return &Actor[K, S]{
		queue:   NewKeyedQueue[K](),
		factory: factory,
		states:  make(map[K]S),
	}
}

func (a *Actor[K, S]) getOrCreate(key K) S {
	a.mu.Lock()
	defer a.mu.Unlock()
	state, ok := a.states[key]
	if !ok {
		if a.factory != nil {
			state = a.factory(key)
		}
		a.states[key] = state
	}
	return state
}

// Lane returns the IdentifiedScheduler bound to key's serial lane.
func (a *Actor[K, S]) Lane(key K) KeyedLane[K] {
	return a.queue.Lane(key)
}

// Do executes fn with key's entity state S on key's serial lane and returns
// its typed result (R, error).
//
// If ctx is already executing on key's own lane, fn runs inline to prevent
// self-deadlock. Otherwise Do submits fn to key's serial lane and blocks until
// completion or ctx cancellation.
func Do[K comparable, S any, R any](
	ctx context.Context,
	a *Actor[K, S],
	key K,
	fn func(state S) (R, error),
) (R, error) {
	var (
		res R
		err error
	)
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return res, nil
	}

	if callerLane := LaneIDFromContext(ctx); callerLane != "" && callerLane == a.queue.Lane(key).LaneID() {
		return fn(a.getOrCreate(key))
	}

	submitErr := a.queue.Submit(ctx, key, func() {
		res, err = fn(a.getOrCreate(key))
	})
	if submitErr != nil {
		var zero R
		return zero, submitErr
	}
	return res, err
}

// Exec executes fn with key's entity state S on key's serial lane and waits
// for completion or ctx cancellation. Same-lane calls run inline.
func (a *Actor[K, S]) Exec(ctx context.Context, key K, fn func(state S) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return nil
	}
	if callerLane := LaneIDFromContext(ctx); callerLane != "" && callerLane == a.queue.Lane(key).LaneID() {
		return fn(a.getOrCreate(key))
	}
	var err error
	if submitErr := a.queue.Submit(ctx, key, func() {
		err = fn(a.getOrCreate(key))
	}); submitErr != nil {
		return submitErr
	}
	return err
}

// Post schedules fn asynchronously on key's serial lane without blocking.
func (a *Actor[K, S]) Post(key K, fn func(state S)) error {
	if fn == nil {
		return nil
	}
	return a.queue.Enqueue(key, func() {
		fn(a.getOrCreate(key))
	})
}

// Delete removes key's state from the Actor on key's serial lane so deletion
// never races with in-flight operations for that key.
func (a *Actor[K, S]) Delete(key K) error {
	return a.queue.Enqueue(key, func() {
		a.mu.Lock()
		delete(a.states, key)
		a.mu.Unlock()
	})
}

// After schedules fn to run once with key's entity state on key's serial lane
// after duration d.
func (a *Actor[K, S]) After(key K, d time.Duration, fn func(state S)) *Timer {
	if fn == nil {
		return After(d, func() {})
	}
	return a.queue.After(key, d, func() {
		fn(a.getOrCreate(key))
	})
}

// Every schedules fn to run repeatedly with key's entity state on key's serial
// lane every interval.
func (a *Actor[K, S]) Every(key K, interval time.Duration, fn func(state S)) *Timer {
	if fn == nil {
		return Every(interval, func() {})
	}
	return a.queue.Every(key, interval, func() {
		fn(a.getOrCreate(key))
	})
}

// ActiveKeys returns the number of keys with active worker lanes.
func (a *Actor[K, S]) ActiveKeys() int {
	return a.queue.ActiveKeys()
}

// Close stops accepting new tasks and drains all queued entity work.
func (a *Actor[K, S]) Close() {
	a.queue.Close()
}
