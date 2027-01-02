---
title: Configuration Reference
description: "Complete API reference of every nano.Option, component.Option, session method, and scheduler primitive."
group: reference
order: 10
---

# Configuration Reference

This reference catalogs every server option in package `nano`, component registration option in package `component`, and core runtime API in `session`, `scheduler`, `codec`, `pipeline`, and `nanotest`.

## Server Options (`nano.Option`)

Pass these functional options to `nano.Listen(addr, opts...)`.

### Core & Serialization

| Option | Default | Description |
| --- | --- | --- |
| `WithComponent(comp component.Component, opts ...component.Option)` | None | Registers a single component and its options directly on the node without constructing a `component.Registry` manually. |
| `WithRegistry(reg *component.Registry)` | Empty `Registry` | Registers a pre-built `component.Registry` served locally by this node. |
| `WithCodec(c codec.Codec)` | `codec.Protobuf()` | Payload codec for handler arguments, responses, and pushes (`codec.Protobuf()`, `codec.JSON()`, or custom `codec.Codec`). |
| `WithDictionary(dict map[string]uint16)` | Disabled | Static route compression map; automatically computes a 16-char SHA-256 `dictVersion`. |
| `WithTimerPrecision(precision time.Duration)` | `1s` | Global scheduler timer tick interval. Panics if `< 1ms`. |
| `WithDebug()` | `false` | Enables verbose internal diagnostic logging. |
| `WithLogger(l nano.Logger)` | Standard `log` | Overrides Nano's internal logger (`Println`, `Fatal`, `Fatalf` — implemented by `*log.Logger`). |

### Transports & TLS

| Option | Default | Description |
| --- | --- | --- |
| `WithClientAddr(addr string)` | `addr` in unified mode | Client-facing TCP, TLS, WebSocket, or Hybrid listen address on Unified or Edge nodes. |
| `WithWebSocket()` | `false` | Enables WebSocket transport (`ws://` or `wss://`) instead of raw TCP. |
| `WithHybridTransport()` | `false` | Enables single-port raw TCP + WebSocket multiplexing. |
| `WithWSPath(path string)` | `""` (`"/"`) | HTTP path registered for WebSocket upgrades (for example, `"/nano"`). |
| `WithCheckOrigin(fn func(*http.Request) bool)` | Allow all | Origin validator for incoming WebSocket upgrade requests. |
| `WithTrustedWebSocketProxies(prefixes ...netip.Prefix)` | `nil` | Trust only the listed proxy networks for WebSocket client addresses. |
| `WithTLS(certFile, keyFile string)` | Plaintext | Enables TLS 1.2+ for both native TCP TLS and WSS listeners. |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | Plugs in a custom `net.Listener` transport (KCP, QUIC, Unix sockets). |

### Handshake, Governance & Performance

| Option | Default | Description |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | Client heartbeat ping interval (timeout is `2 * d`) and cluster member keepalive interval (eviction after `4 * d`). |
| `WithHandshakeTimeout(d time.Duration)` | `0` (disabled) | Read deadline enforced on newly accepted connections until `HandshakeAck` is received. |
| `WithHandshakeValidator(fn func(*session.Session, []byte) error)` | No-op | Validates incoming handshake JSON bytes before completing the handshake. |
| `WithHandshakeHandler(fn func(*session.Session, []byte) (any, error))` | `nil` | Validates handshake bytes and optionally returns a custom `"user"` object or `*cluster.HandshakeError` (`500`/`501`). |
| `WithMaxConnections(maxConns int64)` | `0` (unlimited) | Caps concurrent client connections accepted by this node. |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | Rejects incoming connections when `fn` returns `false`. |
| `WithSingleSession(reason ...string)` | Disabled | Automatically kicks older sessions bound to the same UID (default reason: `"duplicate login"`). |
| `WithWriteBacklog(size int)` | `16` | Per-session outbound channel capacity; values `<= 0` are ignored. |
| `WithWriteFlushInterval(d time.Duration)` | `0` (immediate) | Enables per-session TCP write coalescing flushed every `d` (or at 64 KiB). |

### Interceptors, Errors & Observability

| Option | Default | Description |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | Attaches inbound and outbound message interceptors. |
| `WithMiddleware(mw ...pipeline.Middleware)` | None | Appends around-style middlewares executed around every local component handler. |
| `WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error))` | Log error | Invoked on the handler's scheduler lane whenever a handler or `Result.Then` continuation returns an error or panics. |
| `WithMetrics(m cluster.Metrics)` | `nil` | Attaches lifecycle and latency callbacks (`cluster.MetricsHooks`). |
| `WithHealthAddr(addr string)` | Disabled | Starts an HTTP diagnostics server serving `/healthz`, `/readyz`, and `/stats`. |

### Clustering & Service Discovery

| Option | Default | Description |
| --- | --- | --- |
| `WithSeed()` | `false` | Enables the built-in Seed control plane for member registration, heartbeats, and topology broadcasts. |
| `WithSeedAddr(addr string, retryInterval ...time.Duration)` | `""` (retry `3s`) | Seed node address that Edge and Domain nodes register with. |
| `WithLabel(label string)` | `""` | Human-readable node label exposed in cluster metadata and `/stats`. |
| `WithNodeID(nodeID uint64)` | OS PID | Unique Snowflake node ID for multi-edge session ID generation (calls `session.ResetNodeID`). |
| `WithRemoteServiceRoute(route cluster.RemoteServiceRoute)` | Random selection | Deterministic custom Domain selector for stateful sharding. |
| `WithRPCTimeout(d time.Duration)` | `10s` | Context deadline for inter-node gRPC calls (`<= 0` disables timeout). |
| `WithGRPCOptions(opts ...grpc.DialOption)` | Insecure credentials | Dial options only; does not secure the gRPC server. |
| `WithClusterMTLS(caFile, certFile, keyFile string)` | Off | Mutual TLS for cluster RPCs; supply three PEM files. [TLS 1.3](./transports_and_security.md) |
| `WithOnMemberRemoved(fn func(member cluster.Member))` | `nil` | Invoked on the Seed node when a peer unregisters or times out. |
| `WithDiscovery(d cluster.Discovery)` | Built-in Seed | Plugs in an external discovery backend (etcd, Consul, NATS, Kubernetes). |

### Sentinel Errors & Types (`nano`)

| Symbol | Description |
| --- | --- |
| `nano.Logger` | Logging interface (`Println`, `Fatal`, `Fatalf`) accepted by `WithLogger`. |
| `nano.Group` / `nano.NewGroup(name)` | Concurrency-safe session group (`Add`, `Leave`, `LeaveAll`, `Broadcast`, `Multicast`, `Member`, `Members`, `FindMember`, `Contains`, `Count`, `Close`). |
| `nano.ErrGroupClosed` | Returned when operating on or closing an already-closed `Group`. |
| `nano.ErrMemberNotFound` | Returned when a requested session/UID is not present in a `Group`. |
| `nano.ErrSessionDuplication` | Returned when adding a session that is already in a `Group`. |

## Component Registration & Options (`component`)

Construct a registry with `component.NewRegistry()` and pass options to `reg.Register(comp, opts...)` or `nano.WithComponent(comp, opts...)`:

| Symbol | Description |
| --- | --- |
| `component.Base` | No-op default implementation of `component.Component` (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`). |
| `component.SessionCloser` | Optional interface (`OnSessionClosed(s *session.Session)`) invoked on the component's own scheduler lane when a session closes. |
| `component.NewRegistry() *Registry` | Creates an ordered component registry passed to `nano.WithRegistry`. |
| `component.WithName(name string)` | Overrides the default service name derived from the struct type name. |
| `component.WithNameFunc(fn func(string) string)` | Transforms exported handler method names (for example, `strings.ToLower`). |
| `component.WithDedicatedScheduler()` | Binds the component to its own dedicated single-goroutine `scheduler.Lane`. |
| `component.WithKeyedScheduler(keyFn component.KeyFunc)` | Binds the component to a `scheduler.KeyedQueue[string]` keyed by `keyFn(s)`. |
| `component.WithUIDScheduler()` | Shorthand for keyed scheduling serialized per bound UID (falls back to session ID if unbound). |
| `component.WithSessionScheduler()` | Shorthand for keyed scheduling serialized per session ID. |
| `component.WithConcurrent()` | Executes each handler invocation in its own goroutine for stateless I/O components. |
| `component.WithSchedulerResolver(fn component.SchedulerResolverFunc)` | Dynamically resolves a `scheduler.Scheduler` per session at dispatch time. |

## Core Runtime APIs

### `session` & `*session.Session`

| Symbol / Method | Description |
| --- | --- |
| `s.ID() int64` / `s.UID() int64` | Returns the Snowflake session ID and bound application user ID. |
| `s.Bind(uid int64) error` | Binds a positive UID (returns `session.ErrInvalidUID` if `uid < 1`), marks session dirty, and triggers `session.Lifetime.OnBound` (and `WithSingleSession` eviction if enabled). |
| `s.Context() context.Context` | Returns a context canceled automatically when `Close()`, `Kick()`, or `Lifetime.Close()` runs. |
| `s.Respond(ctx context.Context, v any) error` | Replies to the immutable request MID carried in `ctx` (returns `session.ErrReplyAlreadySent` on double reply, `session.ErrNoRequestMID` on Notify). |
| `s.Push(route string, v any) error` | Pushes a server-initiated event to the client. |
| `s.Call(ctx, route, req, resp) error` | Location-transparent RPC: dispatches onto the target component's lane when local (inline on same-lane calls to avoid self-deadlock), or forwards over gRPC when remote. |
| `s.Notify(route string, v any) error` | Sends a fire-and-forget session-scoped notification to a local or remote service, returning routing/transport errors. |
| `s.Sync() error` / `s.SyncIfDirty() error` / `s.MarkClean()` | Synchronizes bound UID and KV state from a Domain node back to Edge; cluster dispatch calls `SyncIfDirty()` automatically after handler completion. |
| `s.Kick(reason string) error` / `s.Close()` | Sends a protocol-level `packet.Kick` and closes, or closes silently; both cancel `s.Context()`. |
| `s.RemoteAddr() net.Addr` / `s.Router() *session.Router` | Authentic client remote address and sticky service-to-domain bindings (`Bind`, `Find`, `Delete`, `DeleteAddress`, `Addresses`). |
| `s.Set` / `s.Has` / `s.Delete` / `s.Clear` / `s.State` / `s.Restore` | Concurrency-safe KV store (`Set` and `Delete` mark dirty) with typed getters (`Int`, `Int8`..`Int64`, `Uint`, `Uint8`..`Uint64`, `Float32`, `Float64`, `String`, `Value`). |
| `session.FromContext(ctx)` / `MIDFromContext(ctx)` / `RouteFromContext(ctx)` | Extracts the `*Session`, immutable request MID, and route from a handler `context.Context`. |
| `session.Connections` / `session.ResetNodeID(id uint64)` | Live connection tracker and distributed Snowflake ID generator (replaces removed `service` package). |
| `session.Lifetime` | Global lifecycle hooks (`OnClosed`, `OnBound`, `Close`). |

### `scheduler`

| Symbol | Description |
| --- | --- |
| `scheduler.Run()` / `scheduler.Close()` | Runs (restartable) and stops Nano's global main logic goroutine loop. |
| `scheduler.Global()` / `scheduler.Concurrent()` | Returns the global `IdentifiedScheduler` or stateless per-task concurrent `Scheduler`. |
| `scheduler.Post(task)` / `scheduler.PostContext(ctx, task)` / `scheduler.QueueLen()` | Enqueues a closure onto the global scheduler loop and reports pending queue depth. |
| `scheduler.Every(interval, fn)` / `After(delay, fn)` / `Repeat(interval, count, fn)` / `ScheduleCondition(cond, fn)` | Creates repeating, one-shot, fixed-count, or custom-condition timers on the global scheduler. |
| `scheduler.NewLane() *Lane` | Dedicated panic-safe single-goroutine serial lane (`Schedule`, `After`, `Every`, `QueueLen`, `LaneID`, `Close`, `Closed`). |
| `scheduler.NewKeyedQueue[K]() *KeyedQueue[K]` | Generic per-key FIFO serial queue (`Enqueue`, `Submit`, `After`, `Every`, `Lane`, `ActiveKeys`, `Close`) with panic isolation and idle-lane reclamation. |
| `scheduler.Async[T](ctx, fn) *Result[T]` | Launches async work off-lane and returns a typed future with `.Await(ctx)`, `.Then(fn)`, `scheduler.ThenMap`, `.Done()`, and `scheduler.ReadyResult`. |
| `scheduler.NewActor[K, S](factory) *Actor[K, S]` | Manages per-key entity state `S` on a serial lane via `scheduler.Do`, `Exec`, `Post`, `Delete`, `After`, `Every`, `Lane`, `ActiveKeys`, and `Close`. |
| `scheduler.FromContext(ctx)` / `WithScheduler(ctx, s)` / `LaneID(s)` / `LaneIDFromContext(ctx)` | Inspects or attaches the active `Scheduler` and lane identifier in a context. |

### `codec`, `pipeline` & `nanotest`

| Package / Symbol | Description |
| --- | --- |
| `codec.Protobuf()` / `codec.JSON()` | Built-in stateless `codec.Codec` implementations (`Protobuf()` is default) passed to `nano.WithCodec`. |
| `pipeline.New()` / `pipeline.HandlerFunc` / `pipeline.Middleware` | Composable `Inbound()`/`Outbound()` channels and around-style middleware using `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`. |
| `nanotest.NewSession()` / `nanotest.NewNetworkEntity()` | Creates a concurrency-safe in-memory `*session.Session` and recording `*nanotest.NetworkEntity` for unit tests. |
| `nanotest.NewRequestContext(s, mid, route, sched)` | Constructs an immutable request `context.Context` for invoking component handlers directly in unit tests. |
