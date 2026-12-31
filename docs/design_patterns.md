# Design Patterns

This guide summarizes the core architectural patterns recommended when building production servers with Nano.

## 1. Component Lifecycle and Dependency Wiring

Structure domain logic into cohesive components (for example, `Auth`, `Lobby`, `Room`, `Inventory`). Embed `component.Base` and use the lifecycle hooks cleanly:

- **`Init()`**: Initialize internal data structures and wire local state.
- **`AfterInit()`**: Register `session.Lifetime.OnClosed` callbacks, start periodic `scheduler.NewTimer` jobs, and interact with other initialized components.
- **`BeforeShutdown()`**: Flush pending state, notify online clients, and cancel timers.
- **`Shutdown()`**: Close external resources such as database pools or caches.

Nano calls `BeforeShutdown` and `Shutdown` in reverse registration order, mirroring Go's `defer` semantics.

## 2. Single-Goroutine Logic Model and Async I/O

By default, Nano executes every component handler and `scheduler.Timer` callback sequentially on a single main logic goroutine (`scheduler.Sched`).

- **Benefit**: In-memory game state (maps, player inventories, match state) can be mutated directly inside handlers and timers without mutexes or lock-ordering bugs.
- **Rule**: Never perform blocking I/O (SQL queries, Redis calls, external HTTP requests) directly on the scheduler goroutine. Instead, run the I/O in a worker goroutine and post the continuation back to the scheduler using `scheduler.PushTask`:

```go
func (c *Account) LoadProfile(s *session.Session, req *LoadProfileReq) error {
	go func() {
		profile, err := c.repo.Fetch(req.UserID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.Response(&LoadProfileResp{Err: err.Error()})
				return
			}
			c.online[req.UserID] = profile
			_ = s.Response(&LoadProfileResp{Profile: profile})
		})
	}()
	return nil
}
```

## 3. Scaling Hot Components with `LocalScheduler`

When a single logic goroutine becomes a CPU bottleneck (for example, hundreds of independent match rooms running physics or AI loops), bind a component to a per-room scheduler using `component.WithSchedulerName`:

1. Register the component with `component.WithSchedulerName("room_scheduler")`.
2. Implement `scheduler.LocalScheduler` (for example, a dedicated goroutine reading from a buffered channel of `scheduler.Task`).
3. Store the room's scheduler instance on the player's session when they join a room: `s.Set("room_scheduler", roomSched)`.

Nano then dispatches all requests for that service directly to the session's `LocalScheduler`, giving you room-level parallelism while keeping state within each room lock-free.

## 4. Cross-Cutting Concerns with Pipelines

Use `pipeline.Pipeline` (`nano.WithPipeline`) to implement cross-cutting logic without duplicating code across handlers:

- **Inbound channel** (`p.Inbound()`): Authentication checks, rate limiting, metrics, payload decryption, or request tracing before handler execution. Returning a non-nil error short-circuits the call.
- **Outbound channel** (`p.Outbound()`): Bandwidth accounting, encryption, compression, or audit logging before packets are encoded onto the wire.

## 5. Broadcast Fan-Out with `nano.Group`

Prefer `nano.Group` whenever you need to broadcast or multicast the same payload to multiple sessions. `Group.Broadcast` and `Group.Multicast` serialize the payload once and push the resulting bytes to every matching session, avoiding redundant marshaling overhead.

Always remove sessions in a `session.Lifetime.OnClosed` hook so disconnected clients do not accumulate in groups.

## 6. Distributed Cluster Topologies and Custom Routing

In clustered mode, Nano separates responsibilities across three node roles:

- **Master** (`nano.WithMaster()`): Maintains the cluster membership directory, broadcasts member join/leave events, and monitors member heartbeats.
- **Gate** (`nano.WithAdvertiseAddr(...)` + `nano.WithClientAddr(...)`): Terminates client TCP/WebSocket connections, manages handshakes/heartbeats, and forwards requests for remote services over gRPC.
- **Backend** (`nano.WithAdvertiseAddr(...)` without `ClientAddr`): Runs stateful or stateless game services and communicates back to clients transparently via the originating gate node.

When deploying multiple gate nodes, assign each gate a distinct Snowflake node ID via `nano.WithNodeId(id)` to guarantee globally unique session IDs.

For stateful sharding (such as routing all players in the same room or match to the same backend instance), supply a deterministic selector with `nano.WithCustomerRemoteServiceRoute` and use `s.Router().Delete(service)` whenever a session needs to rebind to a different backend node. Stale sticky bindings are also invalidated automatically when a backend node leaves the cluster.

To invoke another cluster service and receive a typed response (or error) while preserving session ownership and routing, use `s.Call(ctx, "Service.Method", req, &resp)`. Call `s.Sync()` from a backend node whenever you bind a UID or update session KV state that should be persisted back to the originating gate.

## 7. Production Hardening, Middleware & Observability

- **Error handling & around middlewares**: Register `nano.WithErrorHandler` to return consistent error responses when handlers fail or panic, and compose `nano.WithMiddleware` for request latency logging, tracing, or authorization checks.
- **Per-key serialization**: When running concurrent handlers on `LocalScheduler` or worker goroutines, use `scheduler.KeyedQueue[K]` to serialize operations per UID, session ID, or room ID without global locks.
- **Session lifecycle & transport protection**: Enable `nano.WithSingleSession("duplicate login")` to automatically kick older sessions with a protocol-level `packet.Kick` frame, and protect public gate endpoints with `nano.WithMaxConnections`, `nano.WithHandshakeTimeout`, `nano.WithIPFilter`, and native TCP TLS (`nano.WithTLSConfig`).
- **Observability & external discovery**: Attach `nano.WithMetrics(&cluster.MetricsHooks{...})` to export telemetry to Prometheus or OpenTelemetry, enable `nano.WithHealthAddr(":8080")` for Kubernetes `/healthz`, `/readyz`, and `/stats` endpoints, and supply `nano.WithDiscovery(...)` or `nano.WithTransport(...)` when integrating external registries (etcd/Consul/Kubernetes) or custom stream transports (KCP/QUIC).
