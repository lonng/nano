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

Nano is a lightweight, high-performance game server networking framework for Go. It provides a clean component architecture, compact binary wire protocol, single-goroutine logic scheduling, and built-in gRPC clustering so you can focus on gameplay and application logic instead of boilerplate networking code.

Full documentation is available online at **[nanogg.dev](https://nanogg.dev)** and in [`docs/`](./docs/get_started.md) across six languages.

Nano is well suited for real-time multiplayer games, social games, mobile game backends, and interactive WebSocket services of any scale.

Join the community on [Discord](https://discord.gg/eHEDrBH5PV) or [Reddit](https://www.reddit.com/r/nanolabs/).

## Features

- **Component-based architecture**: Group handlers into reusable components with lifecycle hooks (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), around-style middlewares (`WithMiddleware`), unified error handling (`WithErrorHandler`), and automatic reflection-based route discovery.
- **Sequential logic scheduling**: All handlers and timers execute sequentially on a single main logic goroutine by default—eliminating lock contention in game logic—with optional per-component `scheduler.LocalScheduler` routing and `scheduler.KeyedQueue` for concurrent workloads.
- **Flexible transports & governance**: First-class support for raw TCP (plain & TLS), WebSocket (WS/WSS), single-port TCP+WebSocket multiplexing (`WithHybridTransport`), pluggable `cluster.Transport` (for KCP/QUIC), connection limits (`WithMaxConnections`), handshake timeouts, and IP filtering.
- **Unified Node Architecture & built-in clustering**: Run every role inside a single zero-RPC **Unified** process, or scale horizontally across **Seed** (or pluggable `cluster.Discovery`), **Edge**, and **Domain** nodes over gRPC—with sticky session routing, session sync (`s.Sync`), session-scoped request-response RPC (`s.Call`), cross-edge batch push, and server-initiated `s.Kick`.
- **Official CLI (`nano`)**: Powered by Cobra (`spf13/cobra`) with shell completion; scaffold unified or clustered projects (`nano init`), generate components and nodes (`nano add`), run local multi-node topologies with `/readyz` gating and hot reload (`nano dev`), and inspect live `/stats` (`nano stats`).
- **Pluggable serialization, pipelines & observability**: Ships with Protocol Buffers (default) and JSON serializers, versioned route dictionary compression, session groups for coalesced multicast/broadcast, inbound/outbound pipelines, metrics hooks (`WithMetrics`), and `/healthz` / `/readyz` / `/stats` probes (`WithHealthAddr`).

## Architecture Overview

Nano cleanly separates transport framing, message pipelines, single-goroutine component execution, and optional gRPC cluster routing:

![Nano Architecture](media/architecture.svg)

A Nano server is composed of one or more [components](./docs/get_started.md#component). Each component exposes handler methods addressed by `<Component>.<Handler>` routes. When a client sends a request or notification, Nano decodes the packet, runs inbound pipeline hooks, unmarshals the payload into the handler's argument type, and dispatches the call to the local scheduler or forwards it over gRPC to a remote domain node:

- `*session.Session`: represents the connected client and stores per-connection state.
- `*PayloadType` or `[]byte`: the deserialized request payload or raw wire bytes.

Inside a handler, reply to the caller with `s.Response(payload)`, push server-initiated events with `s.Push("eventName", payload)`, invoke a session-scoped remote service with `s.Call(ctx, "Service.Method", req, &resp)` or `s.RPC("Service.Method", payload)`, or disconnect gracefully with `s.Kick("reason")`.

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
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/serialize/json"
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
		nano.WithWebSocket(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
	)
}
```

### Handling Asynchronous Work

Keep blocking I/O (such as database queries or external HTTP calls) off the main logic goroutine. Run slow operations in a separate goroutine and marshal state mutations back onto the scheduler with `scheduler.PushTask`:

```go
func (m *PlayerManager) Login(s *session.Session, req *LoginRequest) error {
	go func() {
		player, err := db.QueryPlayer(req.PlayerID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.Response(&LoginResponse{Error: err.Error()})
				return
			}
			m.players[player.ID] = player
			_ = s.Push("Player.LoginSuccess", &LoginResponse{Player: player})
		})
	}()
	return nil
}
```

### Distributed Clustering

Nano implements the **Unified Node Architecture** (`Unified`, `Seed`, `Edge`, `Domain`). Start with a single Unified process and scale horizontally by separating stateful **Edge** ingress nodes and **Domain** service nodes over gRPC without rewriting component handlers.

See the [distributed chat cluster example](./examples/cluster) and the [custom remote routing example](./examples/customerroute) for complete runnable setups.

## Package Layout

| Package | Responsibility |
| --- | --- |
| `nano` | Server entry points (`Listen`, `Shutdown`), functional `Option`s, and session `Group`s |
| `cluster` | Cluster `Node` lifecycle, TCP/WebSocket handlers, gRPC membership, and connection pools |
| `component` | Component lifecycle interfaces and reflection-based handler discovery |
| `session` | Client session state, UID binding, sticky service router, and close hooks |
| `scheduler` | Single-goroutine task queue, timers, and `LocalScheduler` extension point |
| `pipeline` | Composable inbound and outbound message interceptors |
| `serialize` | Pluggable `Serializer` interface with `protobuf` and `json` implementations |
| `service` | Connection counting and distributed Snowflake session ID generation |
| `mock` | In-memory `NetworkEntity` test double for unit-testing handlers |
| `cmd/nano` | Official Cobra-powered `nano` CLI (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`) |

## Documentation

Browse the interactive documentation site at **[nanogg.dev](https://nanogg.dev)**, or read directly in the repository:

| Guide | Topic |
| --- | --- |
| [Getting Started](./docs/get_started.md) | Core concepts, components, handlers, sessions, groups & chat server walkthrough |
| [Nano CLI](./docs/cli.md) | Project scaffolding (`init`), generators (`add`), local cluster orchestrator (`dev`), `stats` & `doctor` |
| [Design Patterns](./docs/design_patterns.md) | Single-goroutine scheduling, async I/O, `LocalScheduler`, `KeyedQueue`, middlewares & pipelines |
| [Communication Protocol](./docs/communication_protocol.md) | Packet framing, handshake negotiation (`user`, `500`/`501`, `dictVersion`), heartbeats & `Kick` |
| [Route Compression](./docs/route_compression.md) | 2-byte dictionary route codes & SHA-256 `dictVersion` reconnect caching |
| [Distributed Clustering](./docs/clustering.md) | Unified Node Architecture (`Unified`/`Seed`/`Edge`/`Domain`), `Session.Sync`, `Session.Call`, custom sharding, batch push & `Discovery` |
| [Transports & Security](./docs/transports_and_security.md) | TCP, native TCP TLS 1.2+, WS/WSS, Hybrid TCP+WS, custom `Transport`, governance & `SingleSession` |
| [Observability & Operations](./docs/observability_and_operations.md) | `MetricsHooks`, `/healthz`/`/readyz`/`/stats`, Kubernetes deployment, graceful shutdown & E2E testing |
| [Configuration Reference](./docs/configuration_reference.md) | Complete reference for every `nano.Option`, `component.Option`, `session`, and `scheduler` API |
| [API Reference (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | Generated Go package documentation |

## Client SDKs & Examples

### Client SDKs

- **JavaScript**: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**: [nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### Ecosystem & Third-Party Plugins

Official third-party plugins, integrations (`cluster.Discovery` backends for etcd/Consul/NATS/Kubernetes, custom `cluster.Transport` adapters such as KCP/QUIC, `cluster.Metrics` exporters for Prometheus/OpenTelemetry, custom serializers), and client SDKs are maintained in the **[Nano Ecosystem](https://github.com/nano-ecosystem)** organization so `github.com/nano-ecosystem/nano` stays lightweight and minimal in dependencies.

### Examples

- [WebSocket Chat Room](./examples/demo/chat) — a complete chat server in ~100 lines of Go
- [Tadpole Demo](./examples/demo/tadpole) — real-time multiplayer browser demo
- [Distributed Cluster Chat](./examples/cluster) — multi-node Seed, Edge, and Chat domain services
- [Custom Remote Service Routing](./examples/customerroute) — custom domain shard selection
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
