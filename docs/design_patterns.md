---
title: Design Patterns
description: "Recommended architectural patterns for building lock-free, scalable, production-grade servers with Nano."
group: start
order: 20
---

# Design Patterns

This guide summarizes proven architectural patterns for building clean, high-throughput servers with Nano.

## 1. Component Lifecycle and Dependency Wiring

Organize domain logic into cohesive components (for example, `Auth`, `Lobby`, `Room`, `Inventory`). Embed `component.Base` and separate lifecycle phases cleanly:

- **`Init()`**: Allocate internal maps and wire dependencies.
- **`AfterInit()`**: Register `session.Lifetime.OnClosed` / `OnBound` callbacks, start `scheduler.NewTimer` jobs, and cross-reference other initialized components.
- **`BeforeShutdown()`**: Cancel timers, flush dirty state, and notify connected players.
- **`Shutdown()`**: Close external pools (databases, caches, queues).

Nano invokes `BeforeShutdown` and `Shutdown` in reverse registration order, matching Go's `defer` semantics.

## 2. Single-Goroutine Logic Model and Async I/O

By default, Nano executes all component handlers and `scheduler.Timer` callbacks sequentially on a single main logic goroutine (`scheduler.Sched`).

- **Benefit**: Domain state (player maps, rooms, match state) can be mutated directly inside handlers and timers without mutexes or deadlock risk.
- **Rule**: Never perform blocking I/O (SQL, Redis, HTTP) on the scheduler goroutine. Run blocking work in a worker goroutine and post the continuation back to the scheduler with `scheduler.PushTask`:

```go
func (a *Account) LoadProfile(s *session.Session, req *LoadProfileReq) error {
	mid := s.LastMid()
	go func() {
		profile, err := a.repo.Fetch(req.UserID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.ResponseMID(mid, &LoadProfileResp{Err: err.Error()})
				return
			}
			a.online[req.UserID] = profile
			_ = s.ResponseMID(mid, &LoadProfileResp{Profile: profile})
		})
	}()
	return nil
}
```

> [!TIP]
> Capture `mid := s.LastMid()` before spawning the goroutine and reply with `s.ResponseMID(mid, ...)` so subsequent requests on the same session cannot overwrite the correlation ID while the async call is in flight.

## 3. Scaling Hot Components with `LocalScheduler`

When one logic goroutine becomes a CPU bottleneck (for example, hundreds of active match rooms running physics or AI ticks), bind a component to a session-scoped scheduler via `component.WithSchedulerName`:

1. Register the component with `component.WithSchedulerName("room_sched")`.
2. Implement `scheduler.LocalScheduler` (`Schedule(task scheduler.Task)`), typically a goroutine draining a buffered task channel.
3. Attach the room's scheduler to each player's session upon joining: `s.Set("room_sched", roomSched)`.

Nano dispatches requests for that component directly to the session's `LocalScheduler`, unlocking room-level parallelism while keeping state inside each room lock-free.

## 4. Per-Key Serialization with `scheduler.KeyedQueue[K]`

When handling concurrent workloads across goroutines or `LocalScheduler` instances where operations on the **same entity key** (such as a player's wallet, guild bank, or match state) must execute strictly in FIFO order, use `scheduler.KeyedQueue[K comparable]`:

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Enqueue(s.UID(), func() {
	// Executes strictly serially for this UID; distinct UIDs run in parallel.
	// Panics are recovered automatically without wedging the lane.
})
```

`KeyedQueue` supports context-aware cancellation (`EnqueueContext`), panic isolation, and automatic reclamation of idle key lanes.

## 5. Cross-Cutting Concerns: Middlewares vs. Pipelines

Nano offers two complementary interception layers:

- **Around Middlewares (`nano.WithMiddleware`)**: Wrap local handler execution (`func(next pipeline.HandlerFunc) pipeline.HandlerFunc`). Ideal for latency measurement, structured logging, tracing spans, panic-aware error enrichment, and route-level authorization.
- **Message Pipelines (`nano.WithPipeline`)**:
  - `Inbound()`: Runs before handler dispatch; returning an error short-circuits execution.
  - `Outbound()`: Runs before outbound `Push`/`Response` encoding; ideal for payload compression, encryption, or bandwidth accounting.
- **Centralized Error Handling (`nano.WithErrorHandler`)**: Receives every non-nil error returned by a handler **and** any recovered handler panic, running on the handler's scheduler goroutine so you can safely send a uniform error reply via `s.Response`.

## 6. Broadcast Fan-Out with `nano.Group`

Use `nano.Group` whenever broadcasting or multicasting to multiple sessions:

- `Group.Broadcast(route, v)` serializes `v` once and delivers it to all members.
- `Group.Multicast(route, v, filter)` serializes `v` once and delivers only to sessions where `filter(s)` returns `true`.
- In distributed clusters, `Group` groups backend sessions by originating gate node and sends one `HandleBatchPush` RPC per gate instead of `N` individual push RPCs.
- Always call `group.Leave(s)` inside `session.Lifetime.OnClosed` to prevent stale references.

## 7. Distributed Session Ownership and Cluster Calls

In multi-node clusters:

- Call `s.Sync()` on a backend node after calling `s.Bind(uid)` or updating session KV keys that must persist back to the originating gate node.
- Use `s.Call(ctx, "Service.Method", req, &resp)` for synchronous session-scoped RPCs with typed responses and remote error propagation.
- Use `s.RPC("Service.Method", payload)` for fire-and-forget session-scoped notifications (routing and transport errors are returned to the caller).
- See [Distributed Clustering](./clustering.md) for sharding, failover, and pluggable service discovery.
