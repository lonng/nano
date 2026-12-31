# Getting Started with Nano

This guide walks you through building your first Nano application: a real-time WebSocket chat room server.

While Nano is designed for game servers, a chat room exercises the same core building blocks—components, handlers, sessions, groups, and real-time broadcasts—without requiring a game client or scene management.

## Prerequisites

- Go 1.26 or later
- Basic familiarity with Go syntax and modules

The complete runnable source code for this tutorial lives in [`examples/demo/chat`](../examples/demo/chat).

## Core Concepts

### Component

A Nano server is assembled from loosely coupled **components**. Every component satisfies `component.Component`, which defines four lifecycle hooks:

- `Init()` — called during startup before serving traffic.
- `AfterInit()` — called after all components have run `Init()`.
- `BeforeShutdown()` — called in reverse registration order when shutting down.
- `Shutdown()` — called in reverse registration order after all `BeforeShutdown()` hooks complete.

Embed `component.Base` to inherit no-op defaults and override only the hooks you need:

```go
type DemoComponent struct {
	component.Base
}
```

### Handler

A **handler** is an exported method on a component that processes incoming client messages. Nano discovers handlers automatically via reflection when a method matches one of two signatures:

```go
// Unmarshaled payload handler (deserialized automatically via the configured Serializer)
func (c *DemoComponent) Echo(s *session.Session, req *EchoRequest) error {
	return s.Response(&EchoResponse{Text: req.Text})
}

// Raw payload handler (receives wire bytes directly)
func (c *DemoComponent) Ping(s *session.Session, raw []byte) error {
	return s.Response(raw)
}
```

### Route

A **route** uniquely identifies a handler or client event.

- **Client-to-server routes** follow the `<Service>.<Handler>` convention (for example, `Room.Message`). You can customize service and handler names using `component.WithName` and `component.WithNameFunc`.
- **Server-to-client routes** identify push events handled by the client SDK (for example, `onMessage` or `onNewUser`).

### Session

A `*session.Session` represents an active client connection and provides a thread-safe key-value store for per-connection state. You can bind an application user ID to a session with `s.Bind(uid)` and clean up resources on disconnect via `session.Lifetime.OnClosed`.

### Group

A `*nano.Group` manages a named collection of sessions for efficient broadcasting (`Broadcast`) and filtered multicasting (`Multicast`). A single session can belong to multiple groups at the same time (for example, a global channel, a guild, and a match room).

### Message Types

Nano supports four message types:

| Type | Direction | Description |
| --- | --- | --- |
| **Request** | Client -> Server | Expects a correlated `Response` from the server via `s.Response`. |
| **Response** | Server -> Client | Replies to a specific client `Request` using its message ID. |
| **Notify** | Client -> Server | Fire-and-forget message that expects no response. |
| **Push** | Server -> Client | Server-initiated event sent via `s.Push`, `Group.Broadcast`, or `Group.Multicast`. |

## Building the Chat Server

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/lonng/nano"
	"github.com/lonng/nano/component"
	"github.com/lonng/nano/serialize/json"
	"github.com/lonng/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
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
)

func NewRoom() *Room {
	return &Room{
		group: nano.NewGroup("room"),
	}
}

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		if err := r.group.Leave(s); err != nil {
			log.Printf("leave group failed: %v", err)
		}
	})
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("New user: %d", s.ID()),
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

	log.SetFlags(log.LstdFlags | log.Llongfile)
	http.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.Dir("web"))))

	nano.Listen(":3250",
		nano.WithIsWebsocket(true),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithWSPath("/nano"),
		nano.WithDebugMode(),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
	)
}
```

### Walkthrough

1. **Define a component**: `Room` embeds `component.Base` and owns a `*nano.Group` to track connected users.
2. **Register disconnect cleanup**: `AfterInit` hooks `session.Lifetime.OnClosed` so disconnected sessions are removed from the room automatically.
3. **Implement handlers**: `Join` binds a demo UID, pushes the current member list, notifies existing peers, adds the session to the group, and responds to the caller. `Message` broadcasts incoming chat payloads to all group members.
4. **Start the server**: Register `Room` in `component.Components` (with lowercase route names `room.join` and `room.message`) and call `nano.Listen` with WebSocket transport and the JSON serializer.

## Next Steps

- Explore the [Communication Protocol](./communication_protocol.md) to understand wire framing or implement a custom client SDK.
- Read [Route Compression](./route_compression.md) to reduce bandwidth on mobile networks.
- Review [Design Patterns](./design_patterns.md) for concurrency, pipelines, and multi-node cluster architectures.
