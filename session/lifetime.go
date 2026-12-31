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

	lifetime struct {
		mu       sync.RWMutex
		onClosed []LifetimeHandler
		onBound  []BindHandler
	}
)

// Lifetime is the global registry for session lifecycle hooks.
var Lifetime = &lifetime{}

// OnClosed registers h to be invoked after a session is closed.
// Note that the underlying network connection is already closed when h runs.
func (lt *lifetime) OnClosed(h LifetimeHandler) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	lt.onClosed = append(lt.onClosed, h)
}

// OnBound registers h to be invoked whenever a session binds to a UID.
func (lt *lifetime) OnBound(h BindHandler) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	lt.onBound = append(lt.onBound, h)
}

// Close invokes all registered OnClosed callbacks for s in registration order.
func (lt *lifetime) Close(s *Session) {
	lt.mu.RLock()
	handlers := make([]LifetimeHandler, len(lt.onClosed))
	copy(handlers, lt.onClosed)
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
