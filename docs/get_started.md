---
title: Getting Started
description: "Build your first real-time Nano server with components, handlers, sessions, groups, and middlewares."
group: start
order: 10
---

# Getting Started with Nano

Nano is a Go framework for real-time game servers. Run components in a single process or distribute them across a gRPC cluster. Use the [CLI](./cli.md) and tests directly or with an AI assistant. The [operations guide](./observability_and_operations.md) shows how to check readiness and which deployment features require an adapter. Neither an AI service nor Kubernetes is required.

## Prerequisites

- **Go 1.26 or later**
- Basic familiarity with Go modules

A complete runnable version of this tutorial lives in [`examples/demo/chat`](../examples/demo/chat).

## Installation

```bash
go get github.com/nano-ecosystem/nano
```

To generate a project with tests, install the [CLI](./cli.md):

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified mygame
```

## Core Concepts

### Component

A Nano application is assembled from loosely coupled **components**. Every component implements `component.Component`, which exposes four lifecycle hooks:

- `Init()` — runs at startup before the server accepts client traffic.
- `AfterInit()` — runs after all registered components have finished `Init()`.
- `BeforeShutdown()` — runs in reverse registration order when the server begins shutting down.
- `Shutdown()` — runs in reverse registration order after all `BeforeShutdown()` hooks complete.

Embed `component.Base` to inherit no-op defaults and override only the hooks you need. If your component tracks per-session state (such as room memberships or player maps), implement `component.SessionCloser` (`OnSessionClosed(s *session.Session)`) so disconnect cleanup runs automatically on the component's **own scheduler lane** without manual mutexes:

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}
```

Register components individually with `nano.WithComponent(comp, opts...)`, or group them into a `component.NewRegistry()` and pass `nano.WithRegistry(reg)`.

### Handler

A **handler** is an exported method on a component that processes client messages. Nano discovers handlers automatically via reflection when a method matches one of the four canonical 3-argument signatures:

```go
// Request/response handler: returning (*Resp, error) replies automatically
// using the immutable request message ID carried in ctx.
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	return &JoinResp{Result: "success"}, nil
}

// Notify (or manual reply) handler: return error only, or call s.Respond(ctx, resp) explicitly.
func (r *Room) Message(ctx context.Context, s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// Raw payload handlers: receive wire bytes directly (returning ([]byte, error) or error).
func (r *Room) Ping(ctx context.Context, s *session.Session, raw []byte) ([]byte, error) {
	return raw, nil
}
```

By default, Nano uses Protocol Buffers (`codec.Protobuf()`). Pass `nano.WithCodec(codec.JSON())` to use JSON, or supply any custom `codec.Codec`.

### Route

A **route** addresses a handler or push event:

- **Client-to-server routes** use `<Service>.<Handler>` (for example, `room.message` or `Room.Message`). Customize names with `component.WithName` and `component.WithNameFunc`.
- **Server-to-client routes** identify push events handled by clients (for example, `onMessage`, `onNewUser`).

### Session

A `*session.Session` represents an active client connection. It provides:

- Globally unique Snowflake ID (`s.ID()`) and optional user binding (`s.Bind(uid)` / `s.UID()`, returning `session.ErrInvalidUID` if `uid < 1`).
- Thread-safe per-connection key-value state (`s.Set`, `s.Has`, `s.Delete`, `s.String`, `s.Int64`, `s.State`, `s.Restore`).
- Request context integration: `s.Context()` (auto-canceled on `Close()` / `Kick()`), `s.Respond(ctx, v)` (guarded against double replies with `session.ErrReplyAlreadySent` and Notify contexts with `session.ErrNoRequestMID`), `session.MIDFromContext(ctx)`, `session.RouteFromContext(ctx)`, and `session.FromContext(ctx)`.
- Client messaging (`s.Push`, `s.Kick("reason")`) and location-transparent service calls (`s.Call(ctx, "Service.Method", req, &resp)`, `s.Notify("Service.Method", payload)`).
- Automatic dirty-session sync on Domain nodes: `s.Bind`, `s.Set`, and `s.Delete` mark the session dirty so cluster dispatch calls `s.SyncIfDirty()` automatically after the handler finishes (with explicit `s.Sync()` available when mid-handler sync is needed).
- Global lifecycle hooks (`session.Lifetime.OnClosed`, `session.Lifetime.OnBound`).

### Group

A `*nano.Group` tracks a named set of sessions for efficient fan-out via `Broadcast` and filtered `Multicast` (returning `nano.ErrGroupClosed` if operated on after `Close()`). Payloads are serialized once per call and pushed across all matching sessions. In clustered mode, pushes targeting sessions on the same Edge node are coalesced automatically into a single batch RPC (`HandleBatchPush`).

### Message Types

| Type | Direction | Description |
| --- | --- | --- |
| **Request** | Client -> Server | Correlated by immutable message ID in `ctx`; return `(*Resp, error)` / `([]byte, error)` or reply via `s.Respond(ctx, v)`. |
| **Response** | Server -> Client | Replies to a client `Request` with the matching message ID. |
| **Notify** | Client -> Server | Fire-and-forget message expecting no response (`s.Respond` returns `session.ErrNoRequestMID`). |
| **Push** | Server -> Client | Server-initiated event sent via `s.Push`, `Group.Broadcast`, or `Group.Multicast`. |

## Building a Chat Server

The example below accepts both raw TCP and WebSocket clients on port `:3250` using `nano.WithHybridTransport()`, logs handler latency via `nano.WithMiddleware`, cleans up disconnects on-lane via `component.SessionCloser`, and returns structured errors via `nano.WithErrorHandler`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
		timer *scheduler.Timer
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	NewUser struct {
		Content string `json:"content"`
	}

	AllMembers struct {
		Members []int64 `json:"members"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}

	ErrorResponse struct {
		Error string `json:"error"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

func (r *Room) AfterInit() {
	r.timer = scheduler.Every(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

// OnSessionClosed implements component.SessionCloser and runs on Room's own lane.
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return nil, err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResponse{Result: "success"}, nil
}

func (r *Room) Message(_ context.Context, _ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	reg := component.NewRegistry()
	reg.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithRegistry(reg),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(ctx, s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(ctx context.Context, s *session.Session, _ string, err error) {
			if _, ok := session.MIDFromContext(ctx); ok {
				_ = s.Respond(ctx, &ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## Testing Your Server

### Unit Testing Handlers with `nanotest`

Test component handlers directly without opening network sockets using `nanotest.NewSession()` and `nanotest.NewRequestContext(...)`:

```go
func TestRoomJoin(t *testing.T) {
	room := NewRoom()
	s, entity := nanotest.NewSession()
	ctx := nanotest.NewRequestContext(s, 1, "room.join", nil)

	resp, err := room.Join(ctx, s, nil)
	if err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if resp.Result != "success" || entity.FindResponseByRoute("onMembers") == nil {
		t.Fatalf("unexpected join result: %+v", resp)
	}
}
```

### Live Client & Diagnostics

You can connect to this server from any official Nano client SDK—[Go](https://github.com/nano-ecosystem/nano-client-go), [TypeScript/JavaScript](https://github.com/nano-ecosystem/nano-client-ts), [Python](https://github.com/nano-ecosystem/nano-client-python), [C#/.NET & Unity](https://github.com/nano-ecosystem/nano-client-csharp), or [Rust](https://github.com/nano-ecosystem/nano-client-rust)—for integration tests, bots, or game clients. For example, in Go (`go get github.com/nano-ecosystem/nano-client-go`):

```go
ctx := context.Background()
c, err := nanoclient.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// or over raw TCP on the exact same port:
// c, err := nanoclient.DialTCP(ctx, "127.0.0.1:3250")
```

Verify runtime diagnostics at any time via the health server configured with `nano.WithHealthAddr(":18080")`:

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## Next Steps

- Read [Nano CLI](./cli.md) to scaffold unified or multi-node clusters and run them locally with `nano dev` and `nano stats`.
- Read [Design Patterns](./design_patterns.md) to master Nano's 4-tier scheduling, `scheduler.Async`/`Result`, `scheduler.Actor`, `SessionCloser`, and location-transparent `s.Call`.
- Read [Communication Protocol](./communication_protocol.md) and [Route Compression](./route_compression.md) to understand wire framing.
- Read [Distributed Clustering](./clustering.md) to scale across Unified, Seed, Edge, and Domain nodes.
