# Nano Handler, Async & Testing Patterns

## 1. Component Registration & Naming

Embed `component.Base` to inherit default no-op lifecycle hooks (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`):

```go
comps := &component.Components{}
comps.Register(
	NewMatch(),
	component.WithName("match"),             // default is Go type name ("Match")
	component.WithNameFunc(strings.ToLower), // route becomes "match.join"
)
```

Valid handler signatures (all other methods are ignored):

```go
func (m *Match) Join(s *session.Session, req *JoinRequest) error
func (m *Match) Ping(s *session.Session, raw []byte) error
```

## 2. Asynchronous I/O (`LastMid` + `ResponseMID` + `KeyedQueue`)

Always capture `mid := s.LastMid()` before leaving the handler goroutine. Combine with `scheduler.KeyedQueue[int64]` to guarantee per-UID serialization for database reads/writes:

```go
type Auth struct {
	component.Base
	queue *scheduler.KeyedQueue[int64]
}

func NewAuth() *Auth {
	return &Auth{queue: scheduler.NewKeyedQueue[int64]()}
}

func (a *Auth) Shutdown() {
	a.queue.Close()
}

func (a *Auth) Login(s *session.Session, req *LoginReq) error {
	mid := s.LastMid() // MUST capture synchronously before async work
	return a.queue.Enqueue(req.UserID, func() {
		profile, err := loadProfileFromDB(req.UserID, req.Token)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.ResponseMID(mid, &LoginResp{Code: 401, Error: err.Error()})
				return
			}
			_ = s.Bind(profile.UID)
			_ = s.ResponseMID(mid, &LoginResp{Code: 0, Name: profile.Name})
		})
	})
}
```

## 3. Per-Component Concurrency (`LocalScheduler`)

To isolate a component (for example, each game table/room) onto its own goroutine:

1. Register the component with `component.WithSchedulerName("room_sched")`.
2. Store an object implementing `scheduler.LocalScheduler` (`Schedule(scheduler.Task)`) on the session via `s.Set("room_sched", roomActor)`.
3. Incoming requests for that component dispatch to `roomActor.Schedule(...)` instead of the global scheduler.

## 4. Middlewares, Error Handling & Pipelines

- **Around-style middleware (`nano.WithMiddleware`)**: Wraps every local handler invocation (earlier middlewares wrap later ones). Ideal for structured logging, latency timing, auth checks, and metrics.
- **Unified error & panic handler (`nano.WithErrorHandler`)**: Runs on the handler's scheduler goroutine whenever a handler returns a non-nil error or panics, so it can safely inspect `s` and send a standardized error reply via `s.Response(...)`.
- **Low-level pipeline (`nano.WithPipeline`)**: `p := pipeline.New(); p.Inbound().PushBack(...)` / `p.Outbound().PushBack(...)` intercepts raw decoded messages before dispatch and before outbound writes.

## 5. Session Groups (`nano.Group`)

`nano.Group` is concurrency-safe and serializes payloads **once** per `Broadcast` / `Multicast` (and coalesces cross-edge pushes grouped by `edgeAddr` into a single `HandleBatchPush` RPC per Edge node in clusters):

```go
g := nano.NewGroup("table-42")
_ = g.Add(s)
_ = g.Broadcast("onState", state)
_ = g.Multicast("onWhisper", msg, func(target *session.Session) bool {
	return target.UID() != s.UID()
})
_ = g.Leave(s)
_ = g.Close()
```

Always call `g.Leave(s)` inside `session.Lifetime.OnClosed(...)`.

## 6. Fast Unit Testing with `github.com/nano-ecosystem/nano/mock`

Use `mock` to test component handlers directly without opening sockets:

```go
func TestRoomJoin(t *testing.T) {
	room := NewRoom()
	entity := mock.NewNetworkEntity()
	s := session.New(entity)

	if err := room.Join(s, nil); err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if s.UID() != s.ID() {
		t.Fatalf("expected UID=%d, got %d", s.ID(), s.UID())
	}
	if entity.LastResponse() == nil {
		t.Fatal("expected non-nil response")
	}
	if room.group.Count() != 1 {
		t.Fatalf("expected 1 group member, got %d", room.group.Count())
	}
}
```
