---
name: nano-app-dev
description: 'Build, configure, and unit-test real-time game servers, chat services, and stateful TCP/WebSocket servers using github.com/nano-ecosystem/nano in Go. Use when creating or modifying Nano components, handlers, sessions, groups, async I/O flows, middlewares, transports, route compression, or handler unit tests.'
---

# Developing Applications with Nano (`github.com/nano-ecosystem/nano`)

Nano is a Go networking framework built around **components**, a **single-goroutine logic scheduler**, a **compact binary wire protocol**, and a **Unified Node Architecture** (`Unified`, `Seed`, `Edge`, `Domain`) with built-in gRPC clustering.

Resolve `references/` paths relative to this skill directory, not the target project directory:

- [Handler, Async & Testing Patterns](references/handler-patterns.md) — valid handler signatures, async `LastMid`/`ResponseMID`, `LocalScheduler`, `KeyedQueue[K]`, `Group`, `Middleware`, `ErrorHandler`, and `mock` unit tests
- [Options Cheat Sheet](references/options-cheat-sheet.md) — verified reference of all `nano.Option` and `component.Option` builders

Online canonical references:
- Documentation index: `https://nanogg.dev/llms.txt`
- Getting Started: `https://nanogg.dev/docs/get_started.md`
- Nano CLI: `https://nanogg.dev/docs/cli.md`
- Design Patterns: `https://nanogg.dev/docs/design_patterns.md`
- Transports & Security: `https://nanogg.dev/docs/transports_and_security.md`
- Configuration Reference: `https://nanogg.dev/docs/configuration_reference.md`

## Scaffolding with the `nano` CLI

When starting a brand-new Nano application or adding components/nodes to an existing `nano.yaml` project, prefer the official Cobra-powered `nano` CLI:

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified --module github.com/acme/mygame mygame   # templates: unified | cluster | ws-chat
nano add component inventory
nano add node --role domain chat                                      # roles: seed | edge | domain
nano dev                                                              # injects NANO_SEED_ADDR; stops edge/unified -> domain -> seed
nano stats --watch 2s                                                 # includes live role column from /stats
```

## Non-Negotiable Rules

1. **Never invent Nano APIs.** Verify every option, method, and signature against [references/options-cheat-sheet.md](references/options-cheat-sheet.md), `go doc github.com/nano-ecosystem/nano`, or the project's resolved module source.
2. **Never block the global scheduler goroutine.** All component handlers and `scheduler` timers run sequentially on one goroutine by default. Offload database queries, external HTTP/RPC calls, and disk I/O to worker goroutines or `scheduler.KeyedQueue[K]`, then marshal state mutations back via `scheduler.PushTask(...)`.
3. **Capture `mid := s.LastMid()` before spawning async work.** When replying asynchronously to a client `Request`, capture `mid := s.LastMid()` synchronously inside the handler and reply later using `s.ResponseMID(mid, resp)` inside `scheduler.PushTask`. Never call `s.Response(resp)` from an async goroutine because `LastMid()` advances as soon as another request arrives.
4. **Match the exact handler signature.** Nano discovers exported component methods only when they match:
   - `func (c *MyComp) Method(s *session.Session, req *MyReq) error`
   - `func (c *MyComp) Method(s *session.Session, raw []byte) error`
   Other signatures are silently ignored during registration.
5. **Always clean up session references on close.** Register a `session.Lifetime.OnClosed` hook (typically in `AfterInit()`) to call `group.Leave(s)` and release per-session application state.
6. **Choose serializer intentionally.** Protocol Buffers (`serialize/protobuf`) is the default. For JSON clients (browsers / WebSocket demos), explicitly pass `nano.WithSerializer(json.NewSerializer())`.
7. **Always test concurrent logic with `-race`.** Run `go test -race -count=1 ./...` after every change.

## Minimal Production-Ready Server Recipe

```go
package main

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/serialize/json"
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

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := r.group.Add(s); err != nil {
		return err
	}
	return s.Response(&JoinResp{Code: 0})
}

func (r *Room) Say(s *session.Session, req *ChatReq) error {
	return r.group.Broadcast("onChat", &ChatNotice{
		UID:     s.UID(),
		Content: req.Content,
	})
}

func main() {
	comps := &component.Components{}
	comps.Register(NewRoom(), component.WithName("room"), component.WithNameFunc(strings.ToLower))

	loggingMW := func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
		return func(s *session.Session, msg *pipeline.Message) error {
			start := time.Now()
			err := next(s, msg)
			log.Printf("route=%s uid=%d dur=%s err=%v", msg.Route, s.UID(), time.Since(start), err)
			return err
		}
	}

	nano.Listen(":3250",
		nano.WithHybridTransport(true), // Single-port TCP + WebSocket
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(comps),
		nano.WithMiddleware(loggingMW),
		nano.WithErrorHandler(func(s *session.Session, route string, err error) {
			_ = s.Response(&JoinResp{Code: 500})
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
| Fast in-memory state updates (match state, inventory, lobby) | Default global single-goroutine scheduler (lock-free) |
| Slow I/O (DB query, payment/auth HTTP call) | Capture `mid := s.LastMid()`, run I/O in goroutine or `KeyedQueue[int64]`, reply via `scheduler.PushTask` + `s.ResponseMID(mid, resp)` |
| Per-UID or per-room serialized async tasks | `scheduler.NewKeyedQueue[int64]()` (`Enqueue` / `Submit`, and `Close()` in `Shutdown()`) |
| High-throughput independent rooms/tables | Attach a `scheduler.LocalScheduler` per room with `component.WithSchedulerName("room_sched")` |

## Verification Loop

Before calling work complete on a Nano application:

```bash
gofmt -l .
go vet ./...
go test -race -count=1 ./...
go build ./...
```

For distributed multi-node architectures (Unified Node Architecture: `Unified`, `Seed`, `Edge`, `Domain`, `Session.Sync`, `Session.Call`, sharding, `cluster.Discovery`), load the `nano-cluster-architect` skill.
