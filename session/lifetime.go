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

package session

import "sync"

type (
	// LifetimeHandler is invoked when a session is closed or its underlying
	// connection drops.
	LifetimeHandler func(*Session)

	// BindHandler is invoked whenever a session binds to a UID via Session.Bind.
	BindHandler func(s *Session, oldUID, newUID int64)

	closedEntry struct {
		id uint64
		fn LifetimeHandler
	}

	lifetime struct {
		mu       sync.RWMutex
		nextID   uint64
		onClosed []closedEntry
		onBound  []BindHandler
	}
)

// Lifetime is the global registry for session lifecycle hooks.
var Lifetime = &lifetime{}

// OnClosed registers h to be invoked after a session is closed.
// Note that the underlying network connection is already closed when h runs.
func (lt *lifetime) OnClosed(h LifetimeHandler) {
	_ = lt.OnClosedCancel(h)
}

// OnClosedCancel registers h to be invoked after a session is closed and
// returns a function that unregisters h. Calling the returned function more
// than once is safe.
func (lt *lifetime) OnClosedCancel(h LifetimeHandler) func() {
	if h == nil {
		return func() {}
	}
	lt.mu.Lock()
	lt.nextID++
	id := lt.nextID
	lt.onClosed = append(lt.onClosed, closedEntry{id: id, fn: h})
	lt.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			lt.mu.Lock()
			defer lt.mu.Unlock()
			for i, entry := range lt.onClosed {
				if entry.id == id {
					lt.onClosed = append(lt.onClosed[:i], lt.onClosed[i+1:]...)
					break
				}
			}
		})
	}
}

// OnBound registers h to be invoked whenever a session binds to a UID.
func (lt *lifetime) OnBound(h BindHandler) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	lt.onBound = append(lt.onBound, h)
}

// Close cancels the session's context and invokes all registered OnClosed
// callbacks for s in registration order.
func (lt *lifetime) Close(s *Session) {
	if s != nil {
		s.cancelContext()
	}

	lt.mu.RLock()
	handlers := make([]LifetimeHandler, len(lt.onClosed))
	for i, entry := range lt.onClosed {
		handlers[i] = entry.fn
	}
	lt.mu.RUnlock()

	for _, h := range handlers {
		h(s)
	}
}

// Bind notifies all registered OnBound callbacks in registration order.
func (lt *lifetime) Bind(s *Session, oldUID, newUID int64) {
	lt.mu.RLock()
	handlers := make([]BindHandler, len(lt.onBound))
	copy(handlers, lt.onBound)
	lt.mu.RUnlock()

	for _, h := range handlers {
		h(s, oldUID, newUID)
	}
}
