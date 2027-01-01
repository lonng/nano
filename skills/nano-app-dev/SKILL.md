---
name: nano-app-dev
description: 'Build, configure, and unit-test real-time game servers, chat services, and stateful TCP/WebSocket servers using github.com/nano-ecosystem/nano in Go. Use when creating or modifying Nano components, 3-arg context handlers, sessions, groups, 4-tier component schedulers, scheduler.Async/Actor flows, codecs, middlewares, transports, route compression, or nanotest unit tests.'
---

# Developing Applications with Nano (`github.com/nano-ecosystem/nano`)

Nano is a Go networking framework built around **components**, **4-tier component-bound schedulers** (`Global`, dedicated `Lane`, keyed `KeyedQueue`, and `Concurrent`), a **compact binary wire protocol**, and a **Unified Node Architecture** (`Unified`, `Seed`, `Edge`, `Domain`) with built-in gRPC clustering.

Resolve `references/` paths relative to this skill directory, not the target project directory:

- [Handler, Async & Testing Patterns](references/handler-patterns.md) — canonical 3-arg handlers, immutable `ctx`-carried MID (`s.Respond(ctx, v)`), 4-tier schedulers, `component.SessionCloser`, `scheduler.Async`/`Result[T]`/`ThenMap`/`Actor[K, S]`, `Group`, `Middleware`, `ErrorHandler`, and `nanotest` unit tests
- [Options Cheat Sheet](references/options-cheat-sheet.md) — verified reference of all `nano.Option` and `component.Option` builders

Online canonical references:
- Documentation index: `https://nanogg.dev/llms.txt`
- Getting Started: `https://nanogg.dev/docs/get_started.md`
- Nano CLI: `https://nanogg.dev/docs/cli.md`
- Design Patterns: `https://nanogg.dev/docs/design_patterns.md`
- Transports & Security: `https://nanogg.dev/docs/transports_and_security.md`
- Configuration Reference: `https://nanogg.dev/docs/configuration_reference.md`

## Scaffolding with the `nano` CLI

When starting a brand-new Nano application or adding components/nodes to an existing `nano.yaml` project, prefer the official `spf13/cobra`-powered `nano` CLI:

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified --module github.com/acme/mygame mygame   # templates: unified | cluster | ws-chat
nano add component inventory
nano add node --role domain chat                                      # roles: seed | edge | domain
nano dev                                                              # injects NANO_SEED_ADDR; stops edge/unified -> domain -> seed
nano stats --watch 2s                                                 # includes live role column from /stats
```

## Non-Negotiable Rules

1. **Never invent Nano APIs.** Verify every option, method, and signature against [references/options-cheat-sheet.md](references/options-cheat-sheet.md), `go doc github.com/nano-ecosystem/nano`, or the project's resolved module source. Root `nano` stays minimal — invoke session RPCs directly via `s.Call(ctx, route, req, &resp)` / `s.Notify(route, payload)` on `*session.Session` and import async/concurrency primitives (`Async`, `Result[T]`, `ThenMap`, `Lane`, `KeyedQueue[K]`, `Actor[K, S]`, `Do`, `Post`) directly from `scheduler`.
2. **Never block the global scheduler goroutine.** By default, component handlers and `scheduler` timers (`Every`, `After`, `Repeat`, `ScheduleCondition`) execute sequentially on Nano's single global goroutine. Either assign the component an isolated scheduler (`component.WithDedicatedScheduler()`, `WithUIDScheduler()`, `WithSessionScheduler()`, `WithKeyedScheduler(fn)`, `WithConcurrent()`, or `WithSchedulerResolver(fn)`) or offload slow I/O with `scheduler.Async(ctx, fn)` and handle the result on the originating lane via `.Then(...)` / `scheduler.ThenMap(...)` (or `.Await(ctx)` inside keyed/concurrent lanes).
3. **Use return values or `s.Respond(ctx, v)` with immutable `ctx`-carried MIDs.** Request handlers returning `(*Resp, error)` (or `([]byte, error)`) send the response automatically. When replying asynchronously or explicitly, pass the handler's `ctx` to `s.Respond(ctx, resp)` — `ctx` carries the immutable request MID (`session.MIDFromContext(ctx)` for tracing/logs), and `s.Context()` cancels automatically when the session closes or is kicked.
4. **Match the canonical 3-arg handler signature.** Nano discovers exported component methods only when they match:
   - `func (c *MyComp) Method(ctx context.Context, s *session.Session, req *MyReq) (*MyResp, error)`
   - `func (c *MyComp) Method(ctx context.Context, s *session.Session, req *MyReq) error`
   - Raw `[]byte` variants: `[]byte` in place of `*MyReq` and/or `*MyResp`
   Other signatures are silently ignored during registration.
5. **Clean up per-session state safely on close.** Implement `component.SessionCloser` (`OnSessionClosed(s *session.Session)`) on stateful components so disconnect cleanup runs on the exact same serial scheduler lane as the component's handlers (eliminating races on dedicated/keyed schedulers). Use `session.Lifetime.OnClosed` only for global cross-cutting hooks.
6. **Choose codec intentionally.** Protocol Buffers (`codec.Protobuf()`) is the default. For JSON clients (browsers / WebSocket demos), explicitly pass `nano.WithCodec(codec.JSON())`.
7. **Always test concurrent logic with `-race` and `nanotest`.** Use `nanotest.NewSession()` and `nanotest.NewRequestContext(...)` for fast socket-free handler tests, and run `go test -race -count=1 ./...` after every change.

## Minimal Production-Ready Server Recipe

```go
package main

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/session"
)

type Room struct {
	component.Base
	group *nano.Group
}

type (
	JoinResp   struct{ Code int `json:"code"` }
	ChatReq    struct{ Content string `json:"content"` }
	ChatNotice struct {
		UID     int64  `json:"uid"`
		Content string `json:"content"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("lobby")}
}

// OnSessionClosed implements component.SessionCloser and runs on Room's
// dedicated scheduler lane, staying race-free with Join and Say.
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(ctx context.Context, s *session.Session, _ []byte) (*JoinResp, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResp{Code: 0}, nil
}

func (r *Room) Say(ctx context.Context, s *session.Session, req *ChatReq) error {
	return r.group.Broadcast("onChat", &ChatNotice{
		UID:     s.UID(),
		Content: req.Content,
	})
}

func main() {
	loggingMW := func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
		return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
			start := time.Now()
			err := next(ctx, s, msg)
			log.Printf("route=%s uid=%d dur=%s err=%v", msg.Route, s.UID(), time.Since(start), err)
			return err
		}
	}

	nano.Listen(":3250",
		nano.WithHybridTransport(), // Single-port TCP + WebSocket
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithComponent(
			NewRoom(),
			component.WithName("room"),
			component.WithNameFunc(strings.ToLower),
			component.WithDedicatedScheduler(),
		),
		nano.WithMiddleware(loggingMW),
		nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error) {
			_ = s.Respond(ctx, &JoinResp{Code: 500})
		}),
		nano.WithMaxConnections(10000),
		nano.WithHandshakeTimeout(10*time.Second),
		nano.WithHeartbeatInterval(30*time.Second),
		nano.WithHealthAddr(":8080"),
	)
}
```

## Choosing Concurrency Primitives

| Workload | Recommended Pattern |
| --- | --- |
| Fast shared in-memory state (small lobby, global config) | Default global single-goroutine scheduler (`Global`, lock-free) |
| Isolated stateful component (lobby, matchmaking, chat room) | `component.WithDedicatedScheduler()` (dedicated `scheduler.Lane`, auto-drained on shutdown) + `component.SessionCloser` |
| Per-player or per-entity serialized state across CPU cores | `component.WithUIDScheduler()`, `component.WithSessionScheduler()`, or `component.WithKeyedScheduler(fn)` (backed by managed `scheduler.KeyedQueue[string]`) |
| Stateless, I/O-bound service (auth proxy, REST gateway) | `component.WithConcurrent()` (one goroutine per request) |
| Custom session-to-lane mapping | `component.WithSchedulerResolver(fn)` returning a `scheduler.Scheduler` (e.g. a room's `*scheduler.Lane` or `actor.Lane(roomID)`) |
| Slow I/O from a serial lane (DB query, external HTTP/RPC) | `scheduler.Async(ctx, fn)` returning `*scheduler.Result[T]`, chained via `.Then(...)` / `scheduler.ThenMap(...)` + `s.Respond(ctx, resp)` (or `.Await(ctx)` in keyed/concurrent lanes) |
| Keyed domain entity state machine (matches, rooms, guilds) | `scheduler.Actor[K, S]` (created with `scheduler.NewActor`) using `scheduler.Do`, `Exec`, `Post`, `Delete`, `After`, `Every`, and `Close()` in `Shutdown()` |

## Verification Loop

Before calling work complete on a Nano application:

```bash
gofmt -l .
go vet ./...
go test -race -count=1 ./...
go build ./...
```

For hot-path performance checks, run `go test -run=^$ -bench=. -benchmem ./...`.

For distributed multi-node architectures (Unified Node Architecture: `Unified`, `Seed`, `Edge`, `Domain`, auto dirty sync `Session.SyncIfDirty`, `Session.Sync`, `Session.Call`, `Session.Notify`, sharding, `cluster.Discovery`), load the `nano-cluster-architect` skill.
