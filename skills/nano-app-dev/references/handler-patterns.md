# Nano Handler, Async & Testing Patterns

## 1. Component Registration & Canonical 3-Arg Handlers

Embed `component.Base` to inherit default no-op lifecycle hooks (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`). Register components individually via `nano.WithComponent(...)` or group them in a `*component.Registry`:

```go
reg := component.NewRegistry()
reg.Register(
	NewMatch(),
	component.WithName("match"),             // default is Go type name ("Match")
	component.WithNameFunc(strings.ToLower), // route becomes "match.join"
	component.WithDedicatedScheduler(),
)

nano.Listen(":3250", nano.WithRegistry(reg))
```

Canonical 3-arg handler signatures (all other methods are ignored):

```go
// Request handlers: Nano automatically sends the returned *Resp / []byte using ctx's immutable MID
func (m *Match) Join(ctx context.Context, s *session.Session, req *JoinRequest) (*JoinResponse, error)
func (m *Match) Echo(ctx context.Context, s *session.Session, raw []byte) ([]byte, error)

// Notify or explicit-response handlers: call s.Respond(ctx, resp) when replying to a Request
func (m *Match) Move(ctx context.Context, s *session.Session, req *MoveNotify) error
func (m *Match) Ping(ctx context.Context, s *session.Session, raw []byte) error
```

## 2. 4-Tier Component-Bound Schedulers & `component.SessionCloser`

Bind the right execution model directly at component registration time:

1. **Global (default)**: All handlers run serially on Nano's single global main logic goroutine (`scheduler.Global()`).
2. **Dedicated (`component.WithDedicatedScheduler()`)**: Component owns a dedicated `*scheduler.Lane` goroutine. Runs concurrently with other components while remaining lock-free internally; drained automatically on `Node.Shutdown`.
3. **Keyed (`component.WithKeyedScheduler(fn)`, `WithUIDScheduler()`, `WithSessionScheduler()`)**: Partitions execution across per-entity serial lanes backed by a managed `*scheduler.KeyedQueue[string]`. Distinct keys scale across cores while same-key requests and `OnSessionClosed` callbacks run strictly in FIFO order.
4. **Concurrent (`component.WithConcurrent()`)**: Executes each incoming request in its own panic-recovered goroutine. Ideal for stateless, I/O-bound services.
5. **Custom Resolver (`component.WithSchedulerResolver(fn)`)**: Type-safe `func(*session.Session) scheduler.Scheduler` returning a custom `*scheduler.Lane`, `KeyedQueue.Lane(key)`, or `Actor.Lane(key)` (falls back to `scheduler.Global()` when `nil`).

Implement `component.SessionCloser` on stateful components so disconnect cleanup runs on the exact same serial lane as the component's handlers:

```go
type Room struct {
	component.Base
	group *nano.Group
}

// OnSessionClosed runs on Room's bound scheduler lane (race-free).
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}
```

## 3. Asynchronous I/O (`scheduler.Async`, `Result[T]`, `Actor[K, S]`, `s.Respond`)

The request `ctx` carries the immutable request MID (`session.MIDFromContext(ctx)`), active `scheduler.Scheduler` (`scheduler.FromContext(ctx)`), and async error handler, and derives from `s.Context()` (which cancels automatically on session close/kick).

### Non-Blocking Continuation on a Serial Lane (`scheduler.Async` + `.Then` + `s.Respond`)

```go
type Auth struct {
	component.Base
}

func (a *Auth) Login(ctx context.Context, s *session.Session, req *LoginReq) error {
	// Runs DB I/O off the scheduler lane; .Then marshals back onto the originating lane.
	scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		return loadProfileFromDB(ctx, req.UserID, req.Token)
	}).Then(func(profile *Profile, err error) error {
		if err != nil {
			return s.Respond(ctx, &LoginResp{Code: 401, Error: err.Error()})
		}
		if err := s.Bind(profile.UID); err != nil {
			return err // routed to nano.WithErrorHandler on the same lane
		}
		return s.Respond(ctx, &LoginResp{Code: 0, Name: profile.Name})
	})
	return nil
}
```

- Use `scheduler.ThenMap(res, func(val T) (U, error) { ... })` to chain typed transformations on the originating serial lane.
- Inside `WithUIDScheduler()`, `WithSessionScheduler()`, or `WithConcurrent()` handlers, you can also fan out multiple `scheduler.Async(ctx, ...)` calls and collect them in straight-line code with `res.Await(ctx)`.
- Use `scheduler.Post(fn)` (global lane) or `scheduler.PostContext(ctx, fn)` (current `ctx`'s lane) when posting ad-hoc callbacks back to a scheduler lane.

### Keyed Entity State Machine (`scheduler.Actor[K, S]`) & Timers

```go
type TableState struct {
	Players map[int64]bool
}

type TableService struct {
	component.Base
	tables *scheduler.Actor[string, *TableState]
}

func NewTableService() *TableService {
	return &TableService{
		tables: scheduler.NewActor(func(_ string) *TableState {
			return &TableState{Players: make(map[int64]bool)}
		}),
	}
}

func (t *TableService) Shutdown() {
	t.tables.Close()
}

func (t *TableService) Seat(ctx context.Context, s *session.Session, req *SeatReq) (*SeatResp, error) {
	count, err := scheduler.Do(ctx, t.tables, req.TableID, func(st *TableState) (int, error) {
		st.Players[s.UID()] = true
		return len(st.Players), nil
	})
	if err != nil {
		return nil, err
	}
	return &SeatResp{Seated: count}, nil
}
```

- Global timers: `scheduler.After(d, fn)`, `scheduler.Every(interval, fn)`, `scheduler.Repeat(interval, count, fn)`, `scheduler.ScheduleCondition(cond, fn)` (restartable via `scheduler.Run()` / `scheduler.Close()`).
- Lane-safe timers: `lane.After(d, fn)` / `lane.Every(d, fn)`, `queue.After(key, d, fn)` / `queue.Every(key, d, fn)`, and `actor.After(key, d, fn)` / `actor.Every(key, d, fn)` dispatch ticks back onto the owning serial lane so state mutations remain lock-free.

## 4. Middlewares, Error Handling & Pipelines

- **Around-style middleware (`nano.WithMiddleware`)**: Wraps every local handler invocation with `pipeline.HandlerFunc` (`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`). Earlier middlewares wrap later ones.
- **Unified error & panic handler (`nano.WithErrorHandler`)**: Signature `func(ctx context.Context, s *session.Session, route string, err error)`. Runs on the handler's scheduler lane whenever a component handler or `Result.Then` continuation returns a non-nil error or panics, so it can safely reply via `s.Respond(ctx, ...)`.
- **Low-level pipeline (`nano.WithPipeline`)**: `p := pipeline.New(); p.Inbound().PushBack(...)` / `p.Outbound().PushBack(...)` intercepts decoded messages using `pipeline.HandlerFunc`.

## 5. Session Helpers & Session Groups (`nano.Group`)

- Session state helpers: `s.Bind(uid)` (returns `session.ErrInvalidUID` when `uid < 1`), `s.Set(k, v)`, `s.Has(k)`, `s.Delete(k)`, typed getters (`s.String`, `s.Int64`, etc.), `s.State()`, `s.Restore(data)`, `s.Clear()`, `s.Context()`.
- Inter-service helpers: `s.Call(ctx, route, req, &resp)` (location-transparent local or cluster RPC) and `s.Notify(route, payload)` (fire-and-forget notify).
- `nano.Group` is concurrency-safe, serializes payloads **once** per `Broadcast` / `Multicast`, and coalesces cross-edge pushes grouped by `edgeAddr` into a single `HandleBatchPush` RPC per Edge node:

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

Clean up group memberships in `OnSessionClosed(s *session.Session)` (`component.SessionCloser`).

## 6. Fast Unit Testing with `github.com/nano-ecosystem/nano/nanotest`

Use `nanotest` to test 3-arg context handlers directly without opening sockets:

```go
func TestRoomJoin(t *testing.T) {
	room := NewRoom()
	s, entity := nanotest.NewSession()
	ctx := nanotest.NewRequestContext(s, 1, "room.join", nil)

	resp, err := room.Join(ctx, s, nil)
	if err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected Code=0, got %d", resp.Code)
	}
	if s.UID() != s.ID() {
		t.Fatalf("expected UID=%d, got %d", s.ID(), s.UID())
	}
	if room.group.Count() != 1 {
		t.Fatalf("expected 1 group member, got %d", room.group.Count())
	}

	// For handlers calling s.Respond(ctx, v) or s.Push(route, v):
	// entity.LastResponse(), entity.FindResponseByMID(1), entity.FindResponseByRoute("onChat")
	_ = entity
}
```
