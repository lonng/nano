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

package component

import "github.com/nano-ecosystem/nano/session"

// Component defines the lifecycle hooks implemented by every Nano service
// component. Embed Base to inherit no-op implementations for hooks you do not
// need.
type Component interface {
	Init()
	AfterInit()
	BeforeShutdown()
	Shutdown()
}

// SessionCloser is an optional interface implemented by components that store
// per-session state (such as room maps or player tables) and want disconnect
// cleanup to execute on the exact same serial scheduler lane as the component's
// message handlers.
//
// Implementing SessionCloser eliminates the common race condition of mutating
// component state inside a global session.Lifetime.OnClosed callback when the
// component uses a dedicated or keyed scheduler.
type SessionCloser interface {
	OnSessionClosed(s *session.Session)
}
