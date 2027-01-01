---
title: Getting Started
description: "Build your first real-time Nano server with components, handlers, sessions, groups, and middlewares."
group: start
order: 10
---

# Getting Started with Nano

This guide walks you through building a complete real-time server with Nano: a WebSocket and TCP chat room that exercises Nano's core primitives—components, handlers, sessions, groups, middlewares, and graceful error handling.

## Prerequisites

- **Go 1.26 or later**
- Basic familiarity with Go modules

A complete runnable version of this tutorial lives in [`examples/demo/chat`](../examples/demo/chat).

## Installation

```bash
go get github.com/nano-ecosystem/nano
```

To scaffold a project with `nano.yaml`, middleware, health probes, and unit tests in seconds, you can also install the official [`nano` CLI](./cli.md):

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template standalone mygame
```

## Core Concepts

### Component

A Nano application is assembled from loosely coupled **components**. Every component implements `component.Component`, which exposes four lifecycle hooks:

- `Init()` — runs at startup before the server accepts client traffic.
- `AfterInit()` — runs after all registered components have finished `Init()`.
- `BeforeShutdown()` — runs in reverse registration order when the server begins shutting down.
- `Shutdown()` — runs in reverse registration order after all `BeforeShutdown()` hooks complete.

Embed `component.Base` to inherit no-op defaults and override only the hooks you need:

```go
type Room struct {
	component.Base
	group *nano.Group
}
```

### Handler

A **handler** is an exported method on a component that processes client messages. Nano discovers handlers automatically via reflection when a method matches one of two signatures:

```go
// Typed payload handler (deserialized automatically via the configured Serializer)
func (r *Room) Message(s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// Raw payload handler (receives wire bytes directly)
func (r *Room) Ping(s *session.Session, raw []byte) error {
	return s.Response(raw)
}
```

By default, Nano uses Protocol Buffers (`serialize/protobuf`). Pass `nano.WithSerializer(json.NewSerializer())` to use JSON.

### Route

A **route** addresses a handler or push event:

- **Client-to-server routes** use `<Service>.<Handler>` (for example, `room.message` or `Room.Message`). Customize names with `component.WithName` and `component.WithNameFunc`.
- **Server-to-client routes** identify push events handled by clients (for example, `onMessage`, `onNewUser`).

### Session

A `*session.Session` represents an active client connection. It provides:

- Globally unique Snowflake ID (`s.ID()`) and optional user binding (`s.Bind(uid)` / `s.UID()`).
- Thread-safe per-connection key-value state (`s.Set`, `s.String`, `s.Int64`, `s.State`, `s.Restore`).
- Client messaging (`s.Response`, `s.Push`, `s.Kick("reason")`) and cluster RPC (`s.Call`, `s.RPC`, `s.Sync`).
- Global lifecycle hooks (`session.Lifetime.OnClosed`, `session.Lifetime.OnBound`).

### Group

A `*nano.Group` tracks a named set of sessions for efficient fan-out via `Broadcast` and filtered `Multicast`. Payloads are serialized once per call and pushed across all matching sessions. In clustered mode, pushes targeting sessions on the same gate node are coalesced automatically into a single batch RPC (`HandleBatchPush`).

### Message Types

| Type | Direction | Description |
| --- | --- | --- |
| **Request** | Client -> Server | Correlated by message ID; server replies via `s.Response(v)`. |
| **Response** | Server -> Client | Replies to a client `Request` with the matching message ID. |
| **Notify** | Client -> Server | Fire-and-forget message expecting no response. |
| **Push** | Server -> Client | Server-initiated event sent via `s.Push`, `Group.Broadcast`, or `Group.Multicast`. |

## Building a Chat Server

The example below accepts both raw TCP and WebSocket clients on port `:3250` using `nano.WithHybridTransport(true)`, logs handler latency via `nano.WithMiddleware`, and returns structured errors via `nano.WithErrorHandler`:

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/serialize/json"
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
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
	r.timer = scheduler.NewTimer(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
		return err
	}
	if err := r.group.Add(s); err != nil {
		return err
	}
	return s.Response(&JoinResponse{Result: "success"})
}

func (r *Room) Message(_ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	components := &component.Components{}
	components.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(s *session.Session, _ string, err error) {
			if s.LastMid() > 0 {
				_ = s.Response(&ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## Testing Your Server

You can connect to this server from any Pomelo-compatible WebSocket/TCP SDK or directly from Go using Nano's multi-transport test client (`tests/e2e/client`):

```go
ctx := context.Background()
c, err := client.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// or over raw TCP on the exact same port:
// c, err := client.DialTCP(ctx, "127.0.0.1:3250")
```

Verify runtime diagnostics at any time via the health server configured with `nano.WithHealthAddr(":18080")`:

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## Next Steps

- Read [Nano CLI](./cli.md) to scaffold standalone or multi-node clusters and run them locally with `nano dev` and `nano stats`.
- Read [Design Patterns](./design_patterns.md) to learn single-goroutine scheduling, async I/O, `LocalScheduler`, and `KeyedQueue`.
- Read [Communication Protocol](./communication_protocol.md) and [Route Compression](./route_compression.md) to understand wire framing.
- Read [Distributed Clustering](./clustering.md) to scale across Coordinator, Gate, and Backend nodes.
