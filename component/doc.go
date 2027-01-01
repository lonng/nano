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

// Package component defines the lifecycle contract, scheduler isolation
// options, and reflection-based handler discovery for Nano services.
//
// # Component Lifecycle
//
// Embed [Base] in any exported struct to satisfy [Component] with no-op
// defaults, then override [Component.Init], [Component.AfterInit],
// [Component.BeforeShutdown], or [Component.Shutdown] as needed. Implement
// [SessionCloser] to receive disconnect notifications on the component's own
// scheduler lane without manual locking.
//
// # Handler Discovery
//
// Exported methods on a registered component become RPC/request handlers when
// they match one of the canonical 3-argument signatures:
//
//	func (*Comp) Method(ctx context.Context, s *session.Session, req *Req) (*Resp, error)
//	func (*Comp) Method(ctx context.Context, s *session.Session, req *Req) error
//	func (*Comp) Method(ctx context.Context, s *session.Session, raw []byte) ([]byte, error)
//	func (*Comp) Method(ctx context.Context, s *session.Session, raw []byte) error
//
// # Scheduler Binding
//
// Pass a scheduler [Option] when registering a component in [Registry] or via
// nano.WithComponent:
//   - Default: Nano's global single-goroutine scheduler ([scheduler.Global]).
//   - [WithDedicatedScheduler]: a dedicated single-goroutine [scheduler.Lane].
//   - [WithKeyedScheduler], [WithUIDScheduler], [WithSessionScheduler]: a
//     [scheduler.KeyedQueue] serializing per entity/UID/session key.
//   - [WithConcurrent]: per-request goroutines for stateless I/O components.
//   - [WithSchedulerResolver]: custom per-session scheduler resolver.
package component
