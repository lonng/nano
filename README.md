# Nano

[![CI][ci-badge]][ci-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Go Report Card][report-badge]][report-url]
[![Website][site-badge]][site-url]
[![License: MIT][license-badge]][license-url]

**English** | [简体中文](./docs/zh-CN/README.md) | [繁體中文](./docs/zh-TW/README.md) | [日本語](./docs/ja/README.md) | [한국어](./docs/ko/README.md) | [Español](./docs/es/README.md)

[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[report-badge]: https://goreportcard.com/badge/github.com/nano-ecosystem/nano
[report-url]: https://goreportcard.com/report/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: LICENSE

Nano is a lightweight, high-performance game server networking framework for Go. It provides a clean component architecture, compact binary wire protocol, pit-of-success component-bound concurrency, and built-in gRPC clustering so you can focus on gameplay and application logic instead of boilerplate networking code.

Full documentation is available online at **[nanogg.dev](https://nanogg.dev)** and in [`docs/`](./docs/get_started.md) across six languages.

Nano is well suited for real-time multiplayer games, social games, mobile game backends, and interactive WebSocket services of any scale.

Join the community on [Discord](https://discord.gg/eHEDrBH5PV) or [Reddit](https://www.reddit.com/r/nanolabs/).

## Features

- **Component-based architecture**: Group handlers into reusable components with lifecycle hooks (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), same-lane disconnect cleanup (`component.SessionCloser`), context-aware around-style middlewares (`WithMiddleware`), unified error handling (`WithErrorHandler`), and canonical 3-argument reflection-based route discovery.
- **Pit-of-success concurrency & 4-tier scheduling**: Execute handlers sequentially on a restartable single main logic goroutine (`scheduler.Global()`) by default—eliminating lock contention in game logic—or scale components with dedicated lanes (`component.WithDedicatedScheduler()`), keyed serial lanes (`component.WithKeyedScheduler`, `WithUIDScheduler`, `WithSessionScheduler`), or stateless concurrency (`component.WithConcurrent()`), backed by `scheduler.Async`/`Result`, `scheduler.KeyedQueue[K]`, and `scheduler.Actor[K, S]`.
- **Flexible transports & governance**: First-class support for raw TCP (plain & TLS via `WithTLS`), WebSocket (`WithWebSocket`), single-port TCP+WebSocket multiplexing (`WithHybridTransport`), pluggable `cluster.Transport` (for KCP/QUIC), connection limits (`WithMaxConnections`), handshake timeouts, and IP filtering.
- **Unified Node Architecture & built-in clustering**: Run every role inside a single zero-RPC **Unified** process, or scale horizontally across **Seed** (or pluggable `cluster.Discovery`), **Edge**, and **Domain** nodes over gRPC—with location-transparent `s.Call`, fire-and-forget `s.Notify`, automatic dirty-session sync (`s.SyncIfDirty` / `s.Sync`), sticky session routing, cross-edge batch push, and server-initiated `s.Kick`.
- **Official CLI (`nano`)**: Powered by Cobra (`spf13/cobra`) with shell completion; scaffold unified or clustered projects (`nano init`), generate components and nodes (`nano add`), run local multi-node topologies with `/readyz` gating and hot reload (`nano dev`), and inspect live `/stats` (`nano stats`).
- **Pluggable codecs, pipelines & observability**: Ships with Protocol Buffers (`codec.Protobuf()`, default) and JSON (`codec.JSON()`) via `nano.WithCodec`, versioned route dictionary compression, session groups for coalesced multicast/broadcast, context-aware inbound/outbound pipelines, metrics hooks (`WithMetrics`), and `/healthz` / `/readyz` / `/stats` probes (`WithHealthAddr`).

## Architecture Overview

Nano cleanly separates transport framing, message pipelines, component-bound scheduling, and optional gRPC cluster routing:

![Nano Architecture](media/architecture.svg)

A Nano server is composed of one or more [components](./docs/get_started.md#component). Each component exposes handler methods addressed by `<Component>.<Handler>` routes. When a client sends a request or notification, Nano decodes the packet, runs inbound pipeline hooks, unmarshals the payload via the configured `codec.Codec`, and dispatches the call to the target component's scheduler lane or forwards it over gRPC to a remote domain node.

Handlers use a canonical 3-argument Go signature:

- `ctx context.Context`: carries the `*session.Session`, immutable request message ID (`session.MIDFromContext`), route (`session.RouteFromContext`), and active `scheduler.Scheduler`, and cancels automatically when the session closes.
- `s *session.Session`: represents the connected client and stores thread-safe per-connection state.
- `req *PayloadType` or `raw []byte`: the deserialized request payload or raw wire bytes.

Return `(*Resp, error)` from a handler to reply automatically using the immutable message ID in `ctx`, or reply explicitly with `s.Respond(ctx, payload)`. Push server-initiated events with `s.Push("eventName", payload)`, invoke local or remote services transparently with `s.Call(ctx, "Service.Method", req, &resp)` or `s.Notify("Service.Method", payload)`, or disconnect gracefully with `s.Kick("reason")`.

## Requirements

- Go 1.26 or later

## Installation

Install the Go library:

```bash
go get github.com/nano-ecosystem/nano
```

Optionally install the official `nano` CLI to scaffold projects, orchestrate local multi-node clusters (`nano dev`), and inspect live `/stats` (`nano stats`):

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame && go mod tidy && nano dev
```

See the [Nano CLI guide](./docs/cli.md) for all commands (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`).

## Quick Start

```go
package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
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

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

// OnSessionClosed runs on Room's own scheduler lane when a client disconnects.
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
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
	nano.Listen(":3250",
		nano.WithWebSocket(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithComponent(
			NewRoom(),
			component.WithName("room"),
			component.WithNameFunc(strings.ToLower),
		),
	)
}
```

### Handling Asynchronous Work

Keep blocking I/O (such as database queries or external HTTP calls) off serial scheduler lanes. Launch async work with `scheduler.Async` and resume on the **exact originating scheduler lane** with `.Then(...)`—no manual goroutines, mutexes, or MID bookkeeping required:

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginRequest) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // routed automatically to nano.WithErrorHandler on this lane
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResponse{Player: player})
	})
	return nil
}
```

### Distributed Clustering

Nano implements the **Unified Node Architecture** (`Unified`, `Seed`, `Edge`, `Domain`). Start with a single Unified process and scale horizontally by separating stateful **Edge** ingress nodes and **Domain** service nodes over gRPC without rewriting component handlers—`s.Call` dispatches locally on-lane or remotely over gRPC transparently, and session mutations auto-sync back to Edge on return.

See the [distributed chat cluster example](./examples/cluster) and the [custom remote routing example](./examples/customroute) for complete runnable setups.

## Package Layout

| Package | Responsibility |
| --- | --- |
| `nano` | Server entry points (`Listen`, `Shutdown`), functional `Option`s, `Logger`, and session `Group`s |
| `cluster` | Cluster `Node` lifecycle, TCP/WebSocket/Hybrid handlers, gRPC membership, and connection pools |
| `component` | Component lifecycle (`Base`, `SessionCloser`), `Registry`, 4-tier scheduler options, and handler discovery |
| `session` | Client session state, UID binding, immutable request contexts, auto dirty sync, Snowflake `Connections`, sticky router, and close hooks |
| `scheduler` | Restartable global scheduler (`Run`, `Post`), timers (`Every`, `After`, `Repeat`, `ScheduleCondition`), `Lane`, `KeyedQueue[K]`, `Actor[K, S]`, and `Async`/`Result` |
| `pipeline` | Composable context-aware inbound/outbound interceptors (`HandlerFunc`) and around-style `Middleware` |
| `codec` | Pluggable `Codec` interface with built-in `Protobuf()` (default) and `JSON()` implementations |
| `nanotest` | Concurrency-safe in-memory `NetworkEntity`, `NewSession`, and `NewRequestContext` for unit-testing handlers |
| `cmd/nano` | Official Cobra-powered `nano` CLI (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`) |

## Documentation

Browse the interactive documentation site at **[nanogg.dev](https://nanogg.dev)**, or read directly in the repository:

| Guide | Topic |
| --- | --- |
| [Getting Started](./docs/get_started.md) | Core concepts, 3-arg handlers, components, sessions, groups & chat server walkthrough |
| [Nano CLI](./docs/cli.md) | Project scaffolding (`init`), generators (`add`), local cluster orchestrator (`dev`), `stats` & `doctor` |
| [Design Patterns](./docs/design_patterns.md) | Pit-of-success concurrency, 4-tier scheduling, `Async`/`Result`, `Actor`, `SessionCloser` & location-transparent `s.Call` |
| [Communication Protocol](./docs/communication_protocol.md) | Packet framing, handshake negotiation (`user`, `500`/`501`, `dictVersion`), heartbeats & `Kick` |
| [Route Compression](./docs/route_compression.md) | 2-byte dictionary route codes & SHA-256 `dictVersion` reconnect caching |
| [Distributed Clustering](./docs/clustering.md) | Unified Node Architecture (`Unified`/`Seed`/`Edge`/`Domain`), auto dirty sync, `Session.Call`, custom sharding, batch push & `Discovery` |
| [Transports & Security](./docs/transports_and_security.md) | TCP, native TCP TLS 1.2+, WS/WSS, Hybrid TCP+WS, custom `Transport`, governance & `SingleSession` |
| [Observability & Operations](./docs/observability_and_operations.md) | `MetricsHooks`, `/healthz`/`/readyz`/`/stats`, Kubernetes deployment, graceful shutdown & E2E testing |
| [Configuration Reference](./docs/configuration_reference.md) | Complete reference for every `nano.Option`, `component.Option`, `session`, `scheduler`, `codec`, `pipeline`, and `nanotest` API |
| [API Reference (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | Generated Go package documentation |

## Client SDKs & Examples

### Client SDKs

- **JavaScript**: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**: [nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### Ecosystem & Third-Party Plugins

Official third-party plugins, integrations (`cluster.Discovery` backends for etcd/Consul/NATS/Kubernetes, custom `cluster.Transport` adapters such as KCP/QUIC, `cluster.Metrics` exporters for Prometheus/OpenTelemetry, custom codecs), and client SDKs are maintained in the **[Nano Ecosystem](https://github.com/nano-ecosystem)** organization so `github.com/nano-ecosystem/nano` stays lightweight and minimal in dependencies.

### Examples

- [WebSocket Chat Room](./examples/demo/chat) — a complete chat server in ~100 lines of Go
- [Tadpole Demo](./examples/demo/tadpole) — real-time multiplayer browser demo
- [Distributed Cluster Chat](./examples/cluster) — multi-node Seed, Edge, and Chat domain services
- [Custom Remote Service Routing](./examples/customroute) — custom domain shard selection
- [Nano Mahjong Server](https://github.com/nano-ecosystem/nanoserver) — full real-world multiplayer game server

## Development

### Running Tests

```bash
make test
# or directly:
go test -v -race -count=1 ./...
```

### End-to-End (E2E) Containerized Tests

Nano ships a multi-topology containerized E2E suite under [`tests/e2e`](./tests/e2e/README.md) covering unified TCP/TLS/Hybrid transports, multi-node sharded clusters, `examples/cluster`, container fault-injection chaos tests, and concurrency stress tests:

```bash
make e2e-unified-tcp-tls
make e2e-cluster-sharded
make e2e-chaos
# or run all topologies sequentially:
make e2e
```

### Linting & Formatting

```bash
make vet
make lint
```

### Regenerating Protocol Buffers

Install the Protocol Buffers compiler and Go plugins:

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

Then regenerate cluster gRPC definitions with:

```bash
make proto
```

### Benchmarks

```bash
make bench
# or directly:
go test -v -tags benchmark ./benchmark/io
```

## AI & Agent Support

Nano is designed to be AI-friendly for both application developers and repository contributors:

- **Repository instructions**: [AGENTS.md](./AGENTS.md) (imported by [CLAUDE.md](./CLAUDE.md) and mirrored in [.github/copilot-instructions.md](./.github/copilot-instructions.md))
- **Agent Skills (`skills/`)**: Browse the [skills catalog](./skills/README.md) or install directly with `npx skills add nano-ecosystem/nano` (covers building Nano apps & clusters as well as opening compliant PRs, Issues, E2E tests, and 6-language docs)
- **Machine-readable web endpoints**: [nanogg.dev/llms.txt](https://nanogg.dev/llms.txt), [nanogg.dev/agents.md](https://nanogg.dev/agents.md), and [nanogg.dev/skills.json](https://nanogg.dev/skills.json)

## Contributing

Contributions are welcome! Please read [CONTRIBUTING.md](./CONTRIBUTING.md) before opening a pull request.

## License

Nano is released under the [MIT License](./LICENSE).
