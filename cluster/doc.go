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

// Package cluster implements Nano's Unified Node runtime, client ingress
// transports, local and remote service dispatch, and gRPC cluster membership.
//
// # Runtime & Transports
//
// [Node] manages a server's lifecycle, optional [Transport] client ingress
// (TCP, TLS, WebSocket, Hybrid TCP+WS on a single port, or custom listeners),
// gRPC inter-node communication, and graceful shutdown. [Handler] owns
// component registration, inbound framing/handshake processing, middleware
// execution, scheduler dispatch, and same-lane [component.SessionCloser]
// cleanup.
//
// # Pluggable Extension Points
//
// External ecosystem packages can extend Nano without modifying core:
//   - [Discovery]: pluggable cluster membership and service discovery (for
//     example etcd, Consul, NATS, or Kubernetes) replacing the built-in Seed
//     gRPC coordinator.
//   - [Transport] / [TransportFunc]: custom client listener transports (for
//     example KCP or QUIC).
//   - [Metrics] / [MetricsHooks]: observability callbacks for connections,
//     handler latency/errors, and remote RPC calls.
//   - [RemoteServiceRoute]: custom routing strategy across Domain replicas.
//
// # Concurrency Guarantees
//
// Each client connection runs dedicated read/write goroutines with optional
// write coalescing. Decoded messages are dispatched onto the target
// component's resolved [scheduler.Scheduler], and session disconnects fan out
// to every registered [component.SessionCloser] on that component's own lane.
package cluster
