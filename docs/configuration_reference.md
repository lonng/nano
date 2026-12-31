---
title: Configuration Reference
description: "Complete API reference of every nano.Option, component.Option, session method, and scheduler primitive."
group: reference
order: 10
---

# Configuration Reference

This reference catalogs every server option in package `nano`, component registration option in package `component`, and core runtime API in `session` and `scheduler`.

## Server Options (`nano.Option`)

Pass these functional options to `nano.Listen(addr, opts...)`.

### Core & Serialization

| Option | Default | Description |
| --- | --- | --- |
| `WithComponents(c *component.Components)` | Empty | Registers the components served locally by this node. |
| `WithSerializer(s serialize.Serializer)` | `protobuf.NewSerializer()` | Payload serializer for handler arguments, responses, and pushes (`serialize/protobuf` or `serialize/json`). |
| `WithDictionary(dict map[string]uint16)` | Disabled | Static route compression map; automatically computes a 16-char SHA-256 `dictVersion`. |
| `WithTimerPrecision(d time.Duration)` | `1s` | Global scheduler timer tick interval. Panics if `< 1ms`. |
| `WithDebugMode()` | `false` | Enables verbose internal connection and message logging. |
| `WithLogger(l log.Logger)` | Standard `log` | Overrides Nano's internal logger. |

### Transports & TLS

| Option | Default | Description |
| --- | --- | --- |
| `WithClientAddr(addr string)` | `addr` in standalone mode | Client-facing TCP/WebSocket listen address on Gate or Standalone nodes. |
| `WithIsWebsocket(enable bool)` | `false` | Enables WebSocket transport (`ws://` or `wss://`) instead of raw TCP. |
| `WithHybridTransport(enable bool)` | `false` | Enables single-port raw TCP + WebSocket multiplexing. |
| `WithWSPath(path string)` | `""` (`"/"`) | HTTP path registered for WebSocket upgrades (for example, `"/nano"`). |
| `WithCheckOriginFunc(fn func(*http.Request) bool)` | Allow all | Origin validator for incoming WebSocket upgrade requests. |
| `WithTLSConfig(cert, key string)` | Plaintext | Enables TLS 1.2+ for both native TCP TLS and WSS listeners. (`WithTSLConfig` is kept as a backward-compatible alias.) |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | Plugs in a custom `net.Listener` transport (KCP, QUIC, Unix sockets). |

### Handshake, Governance & Performance

| Option | Default | Description |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | Client heartbeat ping interval (timeout is `2 * d`) and cluster member keepalive interval (eviction after `4 * d`). |
| `WithHandshakeTimeout(d time.Duration)` | `0` (disabled) | Read deadline enforced on newly accepted connections until `HandshakeAck` is received. |
| `WithHandshakeValidator(fn)` | No-op | Validates incoming handshake JSON bytes before completing the handshake. |
| `WithHandshakeHandler(fn)` | `nil` | Validates handshake bytes and optionally returns a custom `"user"` object or `*cluster.HandshakeError` (`500`/`501`). |
| `WithMaxConnections(n int64)` | `0` (unlimited) | Caps concurrent client connections accepted by this node. |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | Rejects incoming connections when `fn` returns `false`. |
| `WithSingleSession(reason ...string)` | Disabled | Automatically kicks older sessions bound to the same UID (default reason: `"duplicate login"`). |
| `WithWriteBacklog(size int)` | `16` | Per-session outbound channel capacity; values `<= 0` are ignored. |
| `WithWriteFlushInterval(d time.Duration)` | `0` (immediate) | Enables per-session TCP write coalescing flushed every `d` (or at 64 KiB). |

### Interceptors, Errors & Observability

| Option | Default | Description |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | Attaches inbound and outbound message interceptors. |
| `WithMiddleware(mw ...pipeline.Middleware)` | None | Appends around-style middlewares executed around every local component handler. |
| `WithErrorHandler(fn)` | Log error | Invoked on the handler's scheduler goroutine whenever a handler returns an error or panics. |
| `WithMetrics(m cluster.Metrics)` | `nil` | Attaches lifecycle and latency callbacks (`cluster.MetricsHooks`). |
| `WithHealthAddr(addr string)` | Disabled | Starts an HTTP server serving `/healthz`, `/readyz`, and `/stats`. |

### Clustering & Service Discovery

| Option | Default | Description |
| --- | --- | --- |
| `WithMaster()` | `false` | Configures the node as the built-in cluster Master. |
| `WithAdvertiseAddr(addr string, retry ...time.Duration)` | `""` (retry `3s`) | Master service address that Gate and Backend nodes register with. |
| `WithLabel(label string)` | `""` | Human-readable node label exposed in cluster metadata and `/stats`. |
| `WithNodeId(id uint64)` | OS PID | Unique Snowflake node ID for multi-gate session ID generation. |
| `WithCustomerRemoteServiceRoute(fn)` | Random selection | Deterministic custom backend selector for stateful sharding. |
| `WithRPCTimeout(d time.Duration)` | `10s` | Context deadline for inter-node gRPC calls (`<= 0` disables timeout). |
| `WithGrpcOptions(opts ...grpc.DialOption)` | Insecure credentials | Appends custom gRPC dial options (such as mTLS) for inter-node links. |
| `WithUnregisterCallback(fn)` | `nil` | Invoked on the Master node when a peer unregisters or times out. |
| `WithDiscovery(d cluster.Discovery)` | Built-in Master | Plugs in an external discovery backend (etcd, Consul, NATS, Kubernetes). |

## Component Options (`component.Option`)

Pass these options to `components.Register(comp, opts...)`:

| Option | Description |
| --- | --- |
| `component.WithName(name string)` | Overrides the default service name derived from the struct type name. |
| `component.WithNameFunc(fn func(string) string)` | Transforms exported handler method names (for example, `strings.ToLower`). |
| `component.WithSchedulerName(key string)` | Dispatches calls to the `scheduler.LocalScheduler` stored under `key` in the session. |

## Core Runtime APIs

### `*session.Session`

| Method | Description |
| --- | --- |
| `ID() int64` / `UID() int64` | Returns the Snowflake session ID and bound application user ID. |
| `Bind(uid int64) error` | Binds a positive UID to the session and triggers `session.Lifetime.OnBound` (and `WithSingleSession` eviction if enabled). |
| `Response(v any) error` / `ResponseMID(mid uint64, v any) error` | Sends a response to the current or explicitly captured request message ID. |
| `Push(route string, v any) error` | Pushes a server-initiated event to the client. |
| `Call(ctx, route, req, resp) error` | Invokes a synchronous session-scoped RPC on a local or remote service with typed response decoding. |
| `RPC(route string, v any) error` | Sends a fire-and-forget session-scoped notification to a remote service, returning routing/transport errors. |
| `Sync() error` | Synchronizes bound UID and session KV state from a backend node back to the originating gate node. |
| `Kick(reason string) error` | Sends a protocol-level `packet.Kick` notification and closes the client connection. |
| `Close()` | Closes the session without sending a `Kick` frame. |
| `RemoteAddr() net.Addr` | Returns the client's authentic remote address (preserved on backend nodes). |
| `Router() *session.Router` | Exposes sticky service-to-backend bindings (`Bind`, `Find`, `Delete`, `DeleteAddress`, `Addresses`). |
| `Set` / `Remove` / `Clear` / `State` / `Restore` | Thread-safe typed KV storage (`Int`, `Int64`, `String`, `Bool`, `Float64`, `Value`, etc.). |

### `scheduler`

| Symbol | Description |
| --- | --- |
| `scheduler.PushTask(task)` | Enqueues a closure onto Nano's single main logic goroutine. |
| `scheduler.QueueLen() int` | Returns the current pending depth of the global scheduler queue. |
| `scheduler.NewTimer(interval, fn)` / `NewAfterTimer(delay, fn)` | Creates repeating or one-shot timers executed on the scheduler goroutine. |
| `scheduler.LocalScheduler` | Interface (`Schedule(Task)`) for per-room or per-entity concurrent execution. |
| `scheduler.NewKeyedQueue[K]()` | Generic per-key FIFO serial queue with `Enqueue`, `EnqueueContext`, panic isolation, and idle-lane reclamation. |
