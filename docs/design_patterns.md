---
title: Design Patterns
description: "Authoritative guide to Nano's pit-of-success concurrency model, 4-tier component scheduling, race-free async I/O, Actors, and location-transparent calls."
group: start
order: 20
---

# Design Patterns

Nano is designed around a **pit-of-success concurrency model**: the most natural, idiomatic code you write is automatically race-free, deadlock-free, and location-transparent—whether running inside a single Unified process or scaled horizontally across Edge and Domain nodes.

This guide covers the core architectural patterns for building production-grade servers with Nano.

## 1. The Pit-of-Success Concurrency Model

Real-time game and messaging servers traditionally suffer from three recurring classes of bugs:
1. **Shared-state data races** between message handlers, timer callbacks, async I/O completions, and session disconnect hooks.
2. **Request correlation (MID) corruption** when a second request arrives on the same connection while an async handler is still waiting on a database or RPC.
3. **Cross-component deadlocks** when one component calls another synchronously across serial goroutines.

Nano eliminates all three by construction:

- **Immutable request contexts (`ctx`)**: Every incoming request receives a `context.Context` carrying the `*session.Session` (`session.FromContext`), its immutable request message ID (`session.MIDFromContext`), route (`session.RouteFromContext`), and active scheduler (`scheduler.FromContext`). Returning `(*Resp, error)` replies automatically with that exact MID, and explicit `s.Respond(ctx, v)` enforces at-most-once replies (`session.ErrReplyAlreadySent`) and rejects replies on `Notify` requests (`session.ErrNoRequestMID`).
- **Auto-canceled session contexts**: `s.Context()` is canceled automatically when `s.Close()`, `s.Kick()`, or `session.Lifetime.Close()` runs, and every request `ctx` derives from `s.Context()`—so downstream DB queries and RPCs abort promptly when a player disconnects.
- **Component-bound serial lanes**: Each component declares its concurrency tier once at registration time. Handlers, `component.SessionCloser` disconnect hooks, lane-bound timers, and `scheduler.Async(...).Then(...)` continuations all execute on the component's **own lane**.
- **Location-transparent `s.Call`**: Cross-component calls via `s.Call(ctx, "Svc.Method", req, &resp)` dispatch onto the target component's lane when local (executing **inline** if already on that exact lane to prevent self-deadlock) and forward transparently over gRPC when remote.

## 2. Component Lifecycle & Same-Lane Disconnect Cleanup

Organize domain logic into cohesive components (`Auth`, `Lobby`, `Room`, `Inventory`, `Guild`). Embed `component.Base` and separate lifecycle phases cleanly:

- **`Init()`**: Allocate internal maps, queues, or `scheduler.Actor` instances and wire dependencies.
- **`AfterInit()`**: Start timers (`scheduler.Every`, `lane.Every`, `actor.Every`) and cross-reference other initialized components.
- **`BeforeShutdown()`**: Stop timers, flush dirty state, and notify connected players.
- **`Shutdown()`**: Close external pools (databases, caches, queues) and custom `scheduler.Lane` / `KeyedQueue` / `Actor` instances.

Nano invokes `BeforeShutdown` and `Shutdown` in reverse registration order, matching Go's `defer` semantics.

### Prefer `component.SessionCloser` Over Global `OnClosed`

When a component uses a dedicated or keyed scheduler, mutating component-owned maps inside a global `session.Lifetime.OnClosed` callback creates a cross-goroutine data race. Instead, implement `component.SessionCloser`:

```go
type Room struct {
	component.Base
	group   *nano.Group
	players map[int64]*Player
}

// OnSessionClosed runs on Room's exact scheduler lane—no mutex required.
func (r *Room) OnSessionClosed(s *session.Session) {
	delete(r.players, s.ID())
	_ = r.group.Leave(s)
}
```

> [!TIP]
> Reserve `session.Lifetime.OnClosed` and `session.Lifetime.OnBound` for cross-cutting infrastructure (metrics, audit logging, connection registries) whose state is already concurrency-safe. Use `component.SessionCloser` for component-owned state.

## 3. 4-Tier Component-Bound Scheduling

Choose the right isolation tier for each component when registering it with `nano.WithComponent` or `component.NewRegistry().Register`:

| Tier | Option | Backing Primitive | Best For | State Locking |
| --- | --- | --- | --- | --- |
| **1. Global Serial** | *(default)* | `scheduler.Global()` | Most game logic, small/medium servers, cross-component state on one loop | None (single goroutine) |
| **2. Dedicated Lane** | `component.WithDedicatedScheduler()` | `scheduler.Lane` | Hot standalone subsystems (matchmaker, chat hub, leaderboard) | None within component |
| **3. Keyed Serial Lanes** | `component.WithKeyedScheduler(fn)`<br>`component.WithUIDScheduler()`<br>`component.WithSessionScheduler()` | `scheduler.KeyedQueue[string]` | Per-room, per-player, or per-guild parallelism across CPU cores | None per key |
| **4. Stateless Concurrent** | `component.WithConcurrent()` | Per-request goroutine | Pure I/O gateways, auth verifiers, read-only DB/HTTP proxies | Must be stateless or thread-safe |
| **Custom Resolver** | `component.WithSchedulerResolver(fn)` | Any `scheduler.Scheduler` | Dynamic per-session lane routing (e.g., routing directly onto a `scheduler.Lane` or `actor.Lane(roomID)`) | None within target lane |

```go
reg := component.NewRegistry()

// Tier 1: Global single-goroutine loop (default)
reg.Register(NewLobby())

// Tier 2: Dedicated serial goroutine for matchmaking
reg.Register(NewMatchMaker(), component.WithDedicatedScheduler())

// Tier 3: One serial lane per room ID stored on the session
reg.Register(NewRoomService(), component.WithKeyedScheduler(func(s *session.Session) string {
	return s.String("room_id")
}))

// Tier 3 shortcuts: serialize strictly per UID or per session ID
reg.Register(NewInventory(), component.WithUIDScheduler())
reg.Register(NewSessionGate(), component.WithSessionScheduler())

// Tier 4: Per-request goroutines for stateless I/O
reg.Register(NewAuthProxy(), component.WithConcurrent())

// Custom resolver: route directly onto an external Actor or room Lane
reg.Register(NewArena(), component.WithSchedulerResolver(func(s *session.Session) scheduler.Scheduler {
	return arenaActor.Lane(s.String("arena_id"))
}))
```

### Lane-Bound Timers

Global timers (`scheduler.Every`, `scheduler.After`, `scheduler.Repeat`, `scheduler.ScheduleCondition`) execute on `scheduler.Global()`. When owning a dedicated `scheduler.Lane`, `scheduler.KeyedQueue[K]`, or `scheduler.Actor[K, S]`, always schedule timers through the lane itself (`lane.Every`, `lane.After`, `queue.Every`, `queue.After`, `actor.Every`, `actor.After`) so timer callbacks run on the **same serial lane** as entity mutations.

## 4. Race-Free Async I/O with `scheduler.Async` & `Result[T]`

**Golden rule for serial lanes (Tiers 1–3):** never block a shared serial goroutine on SQL, Redis, HTTP, or disk I/O.

Nano provides `scheduler.Async[T](ctx, fn) *scheduler.Result[T]` with two ergonomic consumption patterns:

### Pattern A: Non-Blocking Same-Lane Continuation (`.Then` / `ThenMap`)

Use `.Then(...)` on shared serial lanes (`Global()`, `WithDedicatedScheduler()`, or room-keyed lanes) so the lane immediately keeps processing other players while I/O runs in the background. When the background work completes, Nano marshals `.Then(...)` back onto the **exact originating scheduler lane** captured from `ctx`:

```go
func (a *Account) LoadProfile(ctx context.Context, s *session.Session, req *LoadProfileReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		// Runs in a worker goroutine; ctx cancels automatically if the client disconnects.
		return a.repo.Fetch(ctx, req.UserID)
	}).Then(func(profile *Profile, err error) error {
		// Runs back on Account's exact serial lane!
		if err != nil {
			return err // Forwarded automatically to nano.WithErrorHandler on this lane.
		}
		a.online[req.UserID] = profile
		return s.Respond(ctx, &LoadProfileResp{Profile: profile})
	})
	return nil
}
```

Use `scheduler.ThenMap(res, transformFn)` to chain typed transformations before a final `.Then(...)` or `.Await(ctx)`.

> [!IMPORTANT]
> Because `ctx` carries the immutable request MID, calling `s.Respond(ctx, ...)` inside `.Then(...)` always replies to the exact originating request—even if the client sent five more requests while the query was in flight. Returning an error from `.Then(...)` routes directly into `nano.WithErrorHandler` with the same `ctx`, `s`, and `route`.

### Pattern B: Straight-Line `Await(ctx)`

Inside stateless concurrent handlers (`component.WithConcurrent()`) or per-UID/per-session lanes where waiting for a single user's I/O without blocking other users is desired, you can fan out concurrent operations and join them with `.Await(ctx)`:

```go
func (p *ProfileGateway) Dashboard(ctx context.Context, s *session.Session, req *DashReq) (*DashResp, error) {
	profileRes := scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		return p.profiles.Fetch(ctx, req.UserID)
	})
	walletRes := scheduler.Async(ctx, func(ctx context.Context) (*Wallet, error) {
		return p.wallets.Fetch(ctx, req.UserID)
	})

	profile, err := profileRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	wallet, err := walletRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	return &DashResp{Profile: profile, Wallet: wallet}, nil
}
```

For low-level manual scheduling onto the global loop, `scheduler.Post(task)` and `scheduler.PostContext(ctx, task)` are also available.

## 5. Entity State Ownership with `KeyedQueue[K]` & `Actor[K, S]`

### `scheduler.KeyedQueue[K]`

When you need per-entity FIFO ordering outside component handler dispatch (for example, background webhooks, cross-service callbacks, or per-wallet updates), use `scheduler.KeyedQueue[K comparable]`:

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Submit(ctx, s.UID(), func() {
	// Executes strictly serially for this UID; distinct UIDs run in parallel.
	// Panics are recovered automatically without wedging the lane.
})
```

`KeyedQueue` supports fire-and-forget `Enqueue(key, fn)`, context-aware `Submit(ctx, key, fn)`, lane-bound `After`/`Every`, `Lane(key)`, `ActiveKeys()`, panic isolation, and automatic reclamation of idle key lanes.

### `scheduler.Actor[K, S]`

For stateful domain entities (matches, rooms, guilds, auctions), `scheduler.Actor[K, S]` pairs a `KeyedQueue[K]` with lazy entity creation via a factory function. Callers **never** hold a raw pointer to `S` outside the actor's lane—eliminating data races by construction:

```go
type RoomState struct {
	ID      string
	Players map[int64]string
	Tick    int
}

rooms := scheduler.NewActor(func(roomID string) *RoomState {
	return &RoomState{ID: roomID, Players: make(map[int64]string)}
})
defer rooms.Close()

// Typed request-response against the entity's serial lane:
count, err := scheduler.Do(ctx, rooms, "room-42", func(st *RoomState) (int, error) {
	st.Players[s.UID()] = "ready"
	return len(st.Players), nil
})

// Fire-and-forget mutation, error-returning Exec, lane-bound timer, and eviction:
_ = rooms.Post("room-42", func(st *RoomState) { st.Tick++ })
_ = rooms.Exec(ctx, "room-42", func(st *RoomState) error { return nil })
tickTimer := rooms.Every("room-42", 100*time.Millisecond, func(st *RoomState) { st.Tick++ })
defer tickTimer.Stop()
_ = rooms.Delete("room-42")
```

## 6. Location-Transparent Cross-Component Calls (`s.Call` & `s.Notify`)

Nano's `s.Call(ctx, "Service.Method", req, &resp)` works identically whether `"Service"` lives in the same Unified binary or on a separate Domain node across the cluster:

```go
func (l *Lobby) QuickMatch(ctx context.Context, s *session.Session, req *QuickMatchReq) (*QuickMatchResp, error) {
	var invResp InventoryResp
	if err := s.Call(ctx, "Inventory.CheckTicket", &TicketReq{UID: s.UID()}, &invResp); err != nil {
		return nil, err
	}
	if !invResp.Valid {
		return nil, ErrNoTicket
	}
	s.Set("ticket_id", invResp.TicketID)
	// On a Domain node, session mutations auto-sync back to Edge when QuickMatch returns!
	return &QuickMatchResp{Matched: true}, nil
}
```

How Nano dispatches `s.Call` safely under the hood:

1. **Local component, different lane**: Nano dispatches the call onto the target component's scheduler lane and awaits its result respecting `ctx` cancellation.
2. **Local component, same lane**: Nano compares `scheduler.LaneIDFromContext(ctx)` against the target lane ID. If the caller is **already running on the exact same serial lane** (for example, two default-tier components on `scheduler.Global()`), Nano runs the call **inline** instead of re-enqueuing onto the blocked lane—preventing self-deadlocks automatically.
3. **Remote component (cluster mode)**: Nano selects a target Domain node (via sticky `s.Router()`, `WithRemoteServiceRoute`, or load balancing), forwards the request over gRPC with `ctx` deadline propagation, and decodes the typed response or remote error.

### Automatic Dirty-Session Sync & `s.Notify`

- **Auto dirty sync**: Calling `s.Bind(uid)`, `s.Set(k, v)`, or `s.Delete(k)` automatically marks the session dirty. When a handler finishes on a Domain node, cluster dispatch calls `s.SyncIfDirty()` to push the updated UID and KV state back to the originating Edge node automatically. Call `s.Sync()` explicitly only if you need eager mid-handler propagation before invoking another remote service that inspects that state.
- **Fire-and-forget notifications**: Use `s.Notify("Analytics.Track", event)` when no response payload is needed (routing and transport errors are still returned to the caller).

See [Distributed Clustering](./clustering.md) for custom sharding, failover, and pluggable `cluster.Discovery`.

## 7. Cross-Cutting Concerns: Middlewares, Pipelines & Error Handling

Nano separates transport-level framing hooks from handler-level interception:

- **Around Middlewares (`nano.WithMiddleware`)**: Wrap local handler execution using the 3-argument `pipeline.HandlerFunc` (`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`). Ideal for latency measurement, structured logging, OpenTelemetry spans, rate limiting, and route-level authorization.
- **Message Pipelines (`nano.WithPipeline`)**:
  - `Inbound()`: Runs before handler dispatch; returning an error short-circuits execution.
  - `Outbound()`: Runs before outbound `Push`/`Respond` encoding; ideal for payload compression, encryption, or bandwidth accounting.
- **Centralized Error Handling (`nano.WithErrorHandler`)**:

```go
nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error) {
	log.Printf("route=%s sid=%d err=%v", route, s.ID(), err)
	if _, ok := session.MIDFromContext(ctx); ok {
		_ = s.Respond(ctx, &ErrorResp{Message: err.Error()})
	}
})
```

`WithErrorHandler` receives every non-nil error returned by a handler, any recovered handler panic, **and** any non-nil error returned by a `Result.Then` continuation—always executing on the handler's scheduler lane so replying via `s.Respond(ctx, ...)` is completely safe.

## 8. Broadcast Fan-Out (`nano.Group`) & Unit Testing (`nanotest`)

### Coalesced Broadcasts with `nano.Group`

Use `nano.Group` whenever pushing to multiple sessions:

- `Group.Broadcast(route, v)` serializes `v` once via the configured `codec.Codec` and pushes to all members.
- `Group.Multicast(route, v, filter)` serializes `v` once and pushes only to sessions matching `filter(s)`.
- In distributed clusters, `Group` groups Domain sessions by originating Edge node and sends a single `HandleBatchPush` RPC per Edge instead of `N` individual RPCs.
- Clean up memberships inside `OnSessionClosed(s *session.Session)` (`component.SessionCloser`) to prevent stale references.

### Fast, Socket-Free Unit Tests with `nanotest`

Test handlers, middleware, and async flows deterministically in milliseconds using package `nanotest`:

```go
s, entity := nanotest.NewSession()
ctx := nanotest.NewRequestContext(s, 42, "room.join", scheduler.Global())

resp, err := room.Join(ctx, s, &JoinReq{Room: "alpha"})
// Inspect resp, entity.FindResponseByMID(42), entity.FindResponseByRoute("onMembers"),
// entity.Kicked(), entity.KickReason(), or entity.Closed().
```
