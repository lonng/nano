# Architecture & Invariants

These invariants govern Nano's runtime, cluster protocol, and test suite. Preserve them whenever modifying or reviewing code.

## 1. Multi-Lane Logic Scheduling & Async Primitives

- By default, component handlers and global scheduler timers execute sequentially on a single logic goroutine driven by `scheduler.Run()` / `scheduler.Close()` (`scheduler.Global()`, `scheduler.Post`).
- **Never perform blocking I/O on the global scheduler goroutine** (or inside a shared dedicated lane). Blocking a shared serial lane stalls all handlers and timers assigned to that lane.
- Choose the execution lane per component via `component.Option`:
  - **Global (default)**: Single logic goroutine (`scheduler.Global()`).
  - **`component.WithDedicatedScheduler()`**: Gives the component its own dedicated serial `scheduler.Lane` (lock-free inside the component, parallel with other components; drained automatically on `Node.Shutdown`).
  - **`component.WithUIDScheduler()`** / **`component.WithSessionScheduler()`** / **`component.WithKeyedScheduler(keyFn)`**: Partitions execution across per-entity serial lanes backed by a managed `scheduler.KeyedQueue[string]`. Distinct keys scale across cores while requests and `SessionCloser` callbacks for the same key execute strictly in FIFO order.
  - **`component.WithConcurrent()`**: Runs every request in its own panic-recovered goroutine (`scheduler.Concurrent()`) for stateless, I/O-bound services.
  - **`component.WithSchedulerResolver(fn)`**: Delegates lane selection to a type-safe per-session resolver.
- For async work from a request handler:
  1. Offload blocking I/O with `res := scheduler.Async(ctx, func(ctx context.Context) (T, error) { ... })` (`*scheduler.Result[T]`). Root `nano` deliberately has no redundant wrappers (`nano.Async`, `nano.Call`, `nano.CallAsync` do not exist).
  2. Consume the result non-blockingly on the originating serial lane via `res.Then(func(v T, err error) error { ... })` / `scheduler.ThenMap(res, fn)`, or wait straight-line inside per-UID/per-session/concurrent lanes via `v, err := res.Await(ctx)`.
  3. Reply via `s.Respond(ctx, resp)` (or simply return `(*Resp, error)` in synchronous 2-return handlers). Request message IDs are immutable inside `ctx` with a reply-once guard (`ErrReplyAlreadySent` / `ErrNoRequestMID`); mutable `LastMID`, `Response`, and `ResponseMID` have been removed.
- `scheduler.KeyedQueue[K]` and `scheduler.Actor[K, S]` serialize entity state per key while scaling across CPU cores, detect same-lane re-entrancy via `IdentifiedScheduler.LaneID()` to prevent self-deadlock, and reclaim idle worker lanes automatically. Always `Close()` custom lanes, queues, or actors during component `Shutdown()`.

## 2. Component, Handler & Pipeline Reflection Contract

- Every registered component implements `component.Component` (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), typically by embedding `component.Base`. Mount components via `nano.WithComponent(comp, opts...)` or a pre-built `component.Registry` (`component.NewRegistry()`, `nano.WithRegistry(reg)`).
- Components that maintain per-session state on dedicated or keyed lanes should implement `component.SessionCloser` (`OnSessionClosed(s *session.Session)`), which executes disconnect cleanup on the exact same serial lane as the component's handlers.
- `component/method.go` discovers exported methods matching Nano's canonical 3-arg signatures:
  - `func (c *MyComp) Method(ctx context.Context, s *session.Session, req *MyReq) (*MyResp, error)` (or `[]byte` payload/response; non-nil response is sent automatically using `ctx`'s immutable MID)
  - `func (c *MyComp) Method(ctx context.Context, s *session.Session, req *MyReq) error` (or `[]byte` payload; notify or explicit reply via `s.Respond(ctx, resp)`)
- Non-matching methods are silently ignored during registration.
- `pipeline.HandlerFunc` is `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`.
- Handlers or `Result.Then` continuations returning a non-nil error or panicking are routed to `nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error))` on the handler's scheduler lane and observed by `WithMetrics`.

## 3. Session & Cluster Lifecycle Invariants

- **Snowflake Session IDs**: `session.Connections.SessionID()` (replacing the deleted `service/` package) generates globally unique 64-bit session IDs. In multi-edge clusters, every Edge node must configure a distinct `nano.WithNodeID(id)` (`session.ResetNodeID`) so two Edge nodes never collide on session IDs.
- **Session Context Cancellation (`s.Context()`)**: Every `session.Session` exposes a lifetime `s.Context()` that is canceled automatically when the session closes or is kicked. Request contexts derive from `s.Context()`, canceling in-flight `s.Call`, `scheduler.Async`, or `Result.Await` work cleanly on disconnect.
- **Session State Synchronization (`Session.Sync` / `SyncIfDirty`)**: Domain nodes mirror Edge sessions via `session.NewWithID(sid, remoteEntity)`. Mutations (`s.Bind`, `s.Set`, `s.Delete`, `s.Restore`, `s.Clear`) mark the session dirty, and cluster dispatch automatically invokes `s.SyncIfDirty()` after handler completion. Call `s.Sync()` explicitly if updated UID/state must be visible to a downstream service mid-handler before `s.Call`.
- **Location-Transparent Session RPCs**:
  - `s.Call(ctx, route, req, &resp)` dispatches locally onto the target component's scheduler lane (running inline when already on the same `LaneID` to avoid self-deadlock) or remotely over gRPC anchored to the session's identity, UID, and sticky `Router`, returning remote errors directly.
  - `s.Notify(route, payload)` forwards a fire-and-forget notify message to a remote Domain node.
- **Cross-Edge Coalesced Broadcast (`BatchPusher`)**: `nano.Group.Broadcast` and `Multicast` serialize the payload once and group remote sessions sharing the same Edge node (`BatchKey()`) into a single `HandleBatchPush` gRPC call per Edge.
- **`SessionClosed` Cascade & Zero Leaks**:
  - When a client disconnects from an Edge node (or during Edge `SIGTERM` drain), the Edge closes the client agent, cancels `s.Context()`, invokes component `SessionCloser` hooks and local `session.Lifetime.Close(s)`, and notifies remote Domain nodes via `SessionClosed` RPC.
  - Domain nodes must delete the mirrored session from `Node.sessions`, cancel `s.Context()`, and invoke `SessionCloser` + `session.Lifetime.Close(s)` so application `Group.Leave(s)` callbacks run cleanly.
  - Under `WithSingleSession`, binding a UID that already has active sessions must kick older sessions cleanly before or while tracking the new session without deadlocking on session maps.
- **`Seed.Register` Atomicity**: Seed validates duplicate service addresses and service ownership conflicts **before** mutating its member table or broadcasting `NewMember` notifications.
- **Seed Self-Healing & Failover**: Members re-register automatically when Seed restarts; when a Domain node dies, heartbeat eviction removes it from cluster metadata and invalidates sticky entries in `session.Router` so subsequent requests fail over cleanly.

## 4. Wire Protocol & Backward Compatibility

- **Packet Framing (`internal/packet` & `internal/framing`)**: 4-byte header (`1-byte type + 3-byte big-endian length`, max payload `16 MiB - 1`). Streaming framing lives in `internal/framing` (renamed from `internal/codec`). Never alter wire framing or packet type enums (`Handshake=1`, `HandshakeAck=2`, `Heartbeat=3`, `Data=4`, `Kick=5`).
- **Message Framing (`internal/message`)**: Preserves request/notify/response/push flag bits, base-128 varint message IDs, and 2-byte compressed route codes.
- **Handshake Negotiation**: Supports optional `WithHandshakeValidator` and `WithHandshakeHandler` returning custom `"user"` payloads or `*cluster.HandshakeError` (e.g., `501` old client), plus SHA-256 `dictVersion` route-table caching.
- **Normalized Public API**: Keep exported v0.12 signatures clean and consistent (`codec.Protobuf()`, `codec.JSON()`, `WithCodec`, `WithRegistry`, `WithComponent`, `WithDebug()`, `WithWebSocket()`, `WithHybridTransport()`, `WithCheckOrigin`, `WithTLS`, `WithOnMemberRemoved`, `WithErrorHandler`, `WithLogger(nano.Logger)`, `WithSeed`, `WithSeedAddr`, `WithClientAddr`, `WithRemoteServiceRoute`, `WithGRPCOptions`, `WithNodeID`, `session.ResetNodeID`, `nanotest`). Keep `cmd/nano` and `internal/cli` lightweight (built solely on `spf13/cobra`, zero `urfave/cli`).
- **Protobuf Regeneration**: If you edit `cluster/clusterpb/proto/cluster.proto`, regenerate Go/gRPC code with `make proto` and commit the generated files in the same PR.

## 5. Transport & Governance Invariants

- **`HybridTransport` (`cluster/hybrid.go`)**: Peeks the initial bytes of an accepted TCP connection to route HTTP WebSocket upgrades (`GET `, etc.) to the WebSocket handler and binary Nano frames to the raw TCP handler on a single port.
- **TLS**: Native TCP TLS and WSS (`nano.WithTLS(certFile, keyFile)`) enforce TLS 1.2+ minimum.
- **TCP Write Coalescing (`WithWriteFlushInterval`)**: Buffers outbound writes up to 64 KiB or the flush interval; ensure flush goroutines terminate deterministically on session close with zero leaks.
- **Global `internal/env` State**: Many `nano.With*` options mutate package-level variables in `internal/env`. Tests that modify `env.*` must restore original values in `t.Cleanup(...)` to prevent cross-test pollution.

## 6. Known Testing Pitfalls

1. **Restartable Global Scheduler & Zero-Flake Discipline**: `scheduler.Run()` and `scheduler.Close()` are now cleanly restartable across repeated test runs in a single binary (the pre-v0.12 one-shot `chDie` limitation has been eliminated). Still run `make test` (`go test -v -race -count=1 ./...`) to bypass Go's test cache and verify zero races or flakes.
2. **Handler Unit Testing with `nanotest`**: Use `s, ent := nanotest.NewSession()` and `ctx := nanotest.NewRequestContext(s, mid, route, sched)` to test canonical 3-arg handlers directly in memory without opening sockets.
3. **Benchmarks & Fuzz Targets**: Run `make bench` (`go test -run=^$ -bench=. -benchmem ./...`) after hot-path edits to guard allocations across `internal/framing`, `internal/message`, `scheduler`, `cluster`, and `nano.Group` (plus `make bench-io` for `benchmark/io`). Protocol and manifest parsers maintain Go fuzz targets: `FuzzDecoderDecode` (`internal/framing`), `FuzzMessageDecode` (`internal/message`), and `FuzzParseManifest` (`internal/cli`).
4. **E2E Host Port Allocation (`< 32768`)**: Linux CI runners use `32768–60999` as the ephemeral TCP port range (`ip_local_port_range`). All Docker Compose host-mapped ports in `tests/e2e/docker/` and `examples/cluster/docker-compose.yml` **must stay below `32768`** (currently `24590–24592` for Edge nodes, `2808x` for health endpoints) to avoid random port bind collisions on GitHub Actions.
5. **Zero-Leak Verification**: E2E stress and chaos tests poll `/stats` on every node after clients disconnect and assert `connections == 0`, `activeSessions == 0`, and `schedulerQueueDepth == 0`. Any new transport, session map, lane, or goroutine must clean up completely when connections close.
