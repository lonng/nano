# Architecture & Invariants

These invariants govern Nano's runtime, cluster protocol, and test suite. Preserve them whenever modifying or reviewing code.

## 1. Single-Goroutine Logic Scheduling

- By default, all component handlers and scheduler timers execute sequentially on a single logic goroutine driven by `scheduler.Sched()`.
- **Never perform blocking I/O on the scheduler goroutine** (database queries, external HTTP calls, slow disk I/O, `time.Sleep`). Blocking the scheduler stalls all handlers and timers across the node.
- For async work from a request handler:
  1. Capture `mid := s.LastMid()` **synchronously before spawning the goroutine** (because `s.LastMid()` advances as soon as the next request arrives on the same session).
  2. Run the blocking I/O in a worker goroutine (or a `scheduler.KeyedQueue[K]` lane to preserve per-UID / per-room ordering).
  3. Marshal state mutations and replies back onto the scheduler via `scheduler.PushTask(func() { ... })`, replying with `s.ResponseMID(mid, resp)`.
- Components that need independent concurrency can attach a `scheduler.LocalScheduler` via `component.WithSchedulerName(key)` and store the `LocalScheduler` on the session.
- `scheduler.KeyedQueue[K]` serializes tasks per key while allowing distinct keys to run in parallel, automatically reclaiming idle worker lanes. Always `Close()` it during component `Shutdown()`.

## 2. Component & Handler Reflection Contract

- Every registered component implements `component.Component` (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), typically by embedding `component.Base`.
- `component/method.go` discovers exported methods matching **exact** signatures:
  - `func (c *MyComp) Method(s *session.Session, req *MyReq) error`
  - `func (c *MyComp) Method(s *session.Session, raw []byte) error`
- Non-matching methods are silently ignored during registration. Do not change this signature contract without preserving backward compatibility.
- Handlers returning a non-nil error or panicking are routed to `WithErrorHandler` (running on the handler's scheduler goroutine) and observed by `WithMetrics`.

## 3. Session & Cluster Lifecycle Invariants

- **Snowflake Session IDs**: `service.Connections.SessionID()` generates globally unique 64-bit session IDs. In multi-edge clusters, every Edge node must configure a distinct `nano.WithNodeID(id)` so two Edge nodes never collide on session IDs.
- **Session State Synchronization (`Session.Sync`)**: Domain nodes mirror Edge sessions via `session.NewWithID(sid, remoteEntity)`. When a Domain node calls `s.Bind(uid)` or mutates `s.Set(k, v)`, it must call `s.Sync()` to push the updated UID and state back to the originating Edge node.
- **Session-Scoped RPCs**:
  - `s.Call(ctx, route, req, &resp)` performs a synchronous request-response RPC anchored to the session's identity, UID, and sticky `Router`, returning remote errors directly.
  - `s.RPC(route, payload)` forwards a fire-and-forget notify message to a remote Domain node.
- **Cross-Edge Coalesced Broadcast (`BatchPusher`)**: `nano.Group.Broadcast` and `Multicast` serialize the payload once and group remote sessions sharing the same Edge node (`BatchKey()`) into a single `HandleBatchPush` gRPC call per Edge.
- **`SessionClosed` Cascade & Zero Leaks**:
  - When a client disconnects from an Edge node (or during Edge `SIGTERM` drain), the Edge closes the client agent, invokes local `session.Lifetime.Close(s)`, and notifies remote Domain nodes via `SessionClosed` RPC.
  - Domain nodes must delete the mirrored session from `Node.sessions` **and** invoke `session.Lifetime.Close(s)` so application `Group.Leave(s)` callbacks run cleanly.
  - Under `WithSingleSession`, binding a UID that already has active sessions must kick older sessions cleanly before or while tracking the new session without deadlocking on session maps.
- **`Seed.Register` Atomicity**: Seed validates duplicate service addresses and service ownership conflicts **before** mutating its member table or broadcasting `NewMember` notifications.
- **Seed Self-Healing & Failover**: Members re-register automatically when Seed restarts; when a Domain node dies, heartbeat eviction removes it from cluster metadata and invalidates sticky entries in `session.Router` so subsequent requests fail over cleanly.

## 4. Wire Protocol & Backward Compatibility

- **Packet Framing (`internal/packet`)**: 4-byte header (`1-byte type + 3-byte big-endian length`, max payload `16 MiB - 1`). Never alter wire framing or packet type enums (`Handshake=1`, `HandshakeAck=2`, `Heartbeat=3`, `Data=4`, `Kick=5`).
- **Message Framing (`internal/message`)**: Preserves request/notify/response/push flag bits, base-128 varint message IDs, and 2-byte compressed route codes.
- **Handshake Negotiation**: Supports optional `WithHandshakeValidator` and `WithHandshakeHandler` returning custom `"user"` payloads or `*cluster.HandshakeError` (e.g., `501` old client), plus SHA-256 `dictVersion` route-table caching.
- **API Stability**: Keep exported signatures stable and idiomatic (`WithSeed`, `WithSeedAddr`, `WithClientAddr`, `WithTLSConfig`, `WithWebSocket`, `WithRemoteServiceRoute`, `WithGRPCOptions`, `WithNodeID`, `service.ResetNodeID`). Keep `cmd/nano` and `internal/cli` lightweight (built on `spf13/cobra` without pulling heavy runtime dependencies).
- **Protobuf Regeneration**: If you edit `cluster/clusterpb/proto/cluster.proto`, regenerate Go/gRPC code with `make proto` and commit the generated files in the same PR.

## 5. Transport & Governance Invariants

- **`HybridTransport` (`cluster/hybrid.go`)**: Peeks the initial bytes of an accepted TCP connection to route HTTP WebSocket upgrades (`GET `, etc.) to the WebSocket handler and binary Nano frames to the raw TCP handler on a single port.
- **TLS**: Native TCP TLS and WSS enforce TLS 1.2+ minimum.
- **TCP Write Coalescing (`WithWriteFlushInterval`)**: Buffers outbound writes up to 64 KiB or the flush interval; ensure flush goroutines terminate deterministically on session close with zero leaks.
- **Global `internal/env` State**: Many `nano.With*` options mutate package-level variables in `internal/env`. Tests that modify `env.*` must restore original values in `t.Cleanup(...)` to prevent cross-test pollution.

## 6. Known Testing Pitfalls

1. **Always run `go test` with `-count=1`**: `cluster/node_test.go` (`TestNodeStartup`) calls `scheduler.Close()`, which closes Nano's package-level one-shot `chDie` channel. Running `./cluster` with `-count > 1` in a single test binary will fail on the second iteration. Always use `go test -race -count=1 ./...`.
2. **E2E Host Port Allocation (`< 32768`)**: Linux CI runners use `32768–60999` as the ephemeral TCP port range (`ip_local_port_range`). All Docker Compose host-mapped ports in `tests/e2e/docker/` and `examples/cluster/docker-compose.yml` **must stay below `32768`** (currently `24590–24592` for Edge nodes, `2808x` for health endpoints) to avoid random port bind collisions on GitHub Actions.
3. **Zero-Leak Verification**: E2E stress and chaos tests poll `/stats` on every node after clients disconnect and assert `connections == 0`, `activeSessions == 0`, and `schedulerQueueDepth == 0`. Any new transport, session map, or goroutine must clean up completely when connections close.
