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

// Package nano provides a lightweight, high-performance game server networking
// framework for Go built around the Unified Node Architecture.
//
// # Unified Node Architecture
//
// The same component codebase runs without modification across four deployment
// roles:
//   - Unified: single-process standalone server accepting client connections
//     and executing all components locally (default).
//   - Seed: cluster membership coordinator (enabled with [WithSeed]) that can
//     also host components.
//   - Edge: client-facing gateway node accepting TCP, TLS, WebSocket, or Hybrid
//     connections ([WithClientAddr]) and routing requests to local or remote
//     components.
//   - Domain: internal business-logic node joining via [WithSeedAddr] or a
//     custom [cluster.Discovery] backend.
//
// # Programming & Concurrency Model
//
// Component handlers use a canonical 3-argument Go signature:
//
//	func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error)
//	func (r *Room) Notify(ctx context.Context, s *session.Session, req *Ping) error
//
// The incoming request's immutable message ID is carried automatically by ctx,
// so returning (*Resp, error) replies safely without manual MID management.
// Handlers that defer replies onto asynchronous work use [Async] or [CallAsync]
// (returning a typed [*scheduler.Result]) and either [scheduler.Result.Await]
// in straight-line code or [scheduler.Result.Then] to resume on the exact
// originating serial lane and call [session.Session.Respond].
//
// Components choose their concurrency isolation tier at registration time via
// [component.Option]: default global serial lane, dedicated [scheduler.Lane]
// ([component.WithDedicatedScheduler]), per-key serial lanes
// ([component.WithKeyedScheduler], [component.WithUIDScheduler],
// [component.WithSessionScheduler]), or stateless concurrency
// ([component.WithConcurrent]).
//
// Cross-component calls via [Call] and [CallAsync] are location-transparent:
// local calls dispatch onto the target component's scheduler lane (running
// inline when already on the same lane to avoid self-deadlocks), while remote
// calls forward transparently over gRPC.
package nano
