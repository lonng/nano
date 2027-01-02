# Nano

[![Release][release-badge]][release-url]
[![Go Version][goversion-badge]][goversion-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Website][site-badge]][site-url]
[![Agent Skills][skills-badge]][skills-url]
[![License: MIT][license-badge]][license-url]

[![Go CI][ci-badge]][ci-url]
[![E2E Unified][e2e-unified-badge]][e2e-unified-url]
[![E2E Cluster][e2e-cluster-badge]][e2e-cluster-url]
[![E2E Resilience][e2e-resilience-badge]][e2e-resilience-url]
[![Coverage][coverage-badge]][coverage-url]
[![OpenSSF Scorecard][scorecard-badge]][scorecard-url]
[![Discord][discord-badge]][discord-url]

**English** | [简体中文](./docs/zh-CN/README.md) | [繁體中文](./docs/zh-TW/README.md) | [日本語](./docs/ja/README.md) | [한국어](./docs/ko/README.md) | [Español](./docs/es/README.md)

[release-badge]: https://img.shields.io/github/v/release/nano-ecosystem/nano?sort=semver
[release-url]: https://github.com/nano-ecosystem/nano/releases/latest
[goversion-badge]: https://img.shields.io/github/go-mod/go-version/nano-ecosystem/nano
[goversion-url]: go.mod
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[skills-badge]: https://img.shields.io/badge/AI-Agent_Skills-0d9488.svg
[skills-url]: https://nanogg.dev/skills.json
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: LICENSE
[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[e2e-unified-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml/badge.svg?branch=main
[e2e-unified-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml
[e2e-cluster-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml/badge.svg?branch=main
[e2e-cluster-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml
[e2e-resilience-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml/badge.svg?branch=main
[e2e-resilience-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml
[coverage-badge]: https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/nano-ecosystem/nano/badges/coverage.json
[coverage-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[scorecard-badge]: https://api.scorecard.dev/projects/github.com/nano-ecosystem/nano/badge
[scorecard-url]: https://scorecard.dev/viewer/?uri=github.com/nano-ecosystem/nano
[discord-badge]: https://img.shields.io/badge/Discord-community-5865F2.svg?logo=discord&logoColor=white
[discord-url]: https://discord.gg/eHEDrBH5PV

Nano is a lightweight, high-performance game server networking framework for Go. It combines an official developer CLI (`nano`), a clean component model, compact binary wire framing, pit-of-success component-bound concurrency, and built-in gRPC clustering—so you can go from zero to a running single-process or multi-node game server in seconds.

Full documentation is available online at **[nanogg.dev](https://nanogg.dev)** and in [`docs/`](./docs/get_started.md) across six languages.

Join the community on [Discord](https://discord.gg/eHEDrBH5PV) or [Reddit](https://www.reddit.com/r/nanolabs/).

## Requirements

- Go 1.26 or later

## Quick Start with the `nano` CLI

### 1. Install the `nano` CLI

Install with Go:

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
```

Or download a prebuilt binary for macOS, Linux, or Windows from [GitHub Releases](https://github.com/nano-ecosystem/nano/releases). Verify your environment with:

```bash
nano doctor
```

### 2. Initialize a Project from a Template

Scaffold a runnable project with `nano.yaml`, starter components, and unit tests:

```bash
# Single-process Unified server (default — TCP + WebSocket on one port)
nano init mygame

# Or a distributed Seed + Edge + Domain cluster topology
nano init mygame -t cluster -m github.com/acme/mygame

# Or an interactive WebSocket chat server with a browser UI
nano init mygame -t ws-chat
```

### 3. Start Developing with `nano dev`

```bash
cd mygame
go mod tidy
nano dev
```

`nano dev` reads `nano.yaml`, launches every node in dependency order (`seed` → `domain` → `edge` / `unified`), injects `NANO_SEED_ADDR`, waits for `/readyz` health probes, and automatically rebuilds & restarts nodes when you edit `.go` files.

### 4. Grow & Inspect Your Topology

```bash
# Generate a new component + nanotest unit test
nano add component Match

# Add a new Domain node and register it in nano.yaml
nano add node match -r domain

# Inspect live /healthz, /readyz, roles, and /stats across all nodes
nano stats --watch
```

See the [Nano CLI guide](./docs/cli.md) for all commands (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`).

> **Using Nano directly as a Go library?** Add it to an existing module with `go get github.com/nano-ecosystem/nano`.

## Writing Components

Once `nano init` scaffolds your server, you focus purely on component logic. Handlers use a canonical 3-argument Go signature—returning `(*Resp, error)` automatically replies using the immutable request message ID carried in `ctx`, and `OnSessionClosed` runs on the component's own scheduler lane with zero locks:

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResp, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResp{Members: r.group.Count()}, nil
}
```

### Asynchronous I/O & Location-Transparent Calls

Keep blocking I/O (DB queries, external HTTP) off serial lanes with `scheduler.Async`: `.Then(...)` resumes on the **exact originating scheduler lane** without manual mutexes or MID tracking. Call another component via `s.Call(ctx, "Service.Method", req, &resp)`—it dispatches locally on-lane in Unified mode or transparently over gRPC in a distributed cluster:

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // routed automatically to nano.WithErrorHandler on this lane
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResp{Player: player})
	})
	return nil
}
```

## Features

- **CLI-first developer workflow (`nano`)**: Powered by Cobra (`spf13/cobra`) with shell completion; scaffold unified or clustered projects (`nano init`), generate components and nodes (`nano add`), orchestrate local multi-node topologies with `/readyz` gating and hot reload (`nano dev`), and inspect live `/stats` (`nano stats`).
- **Component-based architecture**: Group handlers into reusable components with lifecycle hooks (`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), same-lane disconnect cleanup (`component.SessionCloser`), context-aware around-style middlewares (`WithMiddleware`), unified error handling (`WithErrorHandler`), and canonical 3-argument reflection-based route discovery.
- **Pit-of-success concurrency & 4-tier scheduling**: Execute handlers sequentially on a restartable single main logic goroutine (`scheduler.Global()`) by default—eliminating lock contention in game logic—or scale components with dedicated lanes (`component.WithDedicatedScheduler()`), keyed serial lanes (`component.WithKeyedScheduler`, `WithUIDScheduler`, `WithSessionScheduler`), or stateless concurrency (`component.WithConcurrent()`), backed by `scheduler.Async`/`Result`, `scheduler.KeyedQueue[K]`, and `scheduler.Actor[K, S]`.
- **Flexible transports & governance**: First-class support for raw TCP (plain & TLS via `WithTLS`), WebSocket (`WithWebSocket`), single-port TCP+WebSocket multiplexing (`WithHybridTransport`), pluggable `cluster.Transport` (for KCP/QUIC), connection limits (`WithMaxConnections`), handshake timeouts, and IP filtering.
- **Unified Node Architecture & built-in clustering**: Run every role inside a single zero-RPC **Unified** process, or scale horizontally across **Seed** (or pluggable `cluster.Discovery`), **Edge**, and **Domain** nodes over gRPC—with location-transparent `s.Call`, fire-and-forget `s.Notify`, automatic dirty-session sync (`s.SyncIfDirty` / `s.Sync`), sticky session routing, cross-edge batch push, and server-initiated `s.Kick`.
- **Pluggable codecs, pipelines & observability**: Ships with Protocol Buffers (`codec.Protobuf()`, default) and JSON (`codec.JSON()`) via `nano.WithCodec`, versioned route dictionary compression, session groups for coalesced multicast/broadcast, context-aware inbound/outbound pipelines, metrics hooks (`WithMetrics`), and `/healthz` / `/readyz` / `/stats` probes (`WithHealthAddr`).

## Architecture Overview

Nano cleanly separates transport framing, message pipelines, component-bound scheduling, and optional gRPC cluster routing:

![Nano Architecture](media/architecture.svg)

A Nano server is composed of one or more [components](./docs/get_started.md#component). Each component exposes handler methods addressed by `<Component>.<Handler>` routes. When a client sends a request or notification, Nano decodes the packet, runs inbound pipeline hooks, unmarshals the payload via the configured `codec.Codec`, and dispatches the call to the target component's scheduler lane or forwards it over gRPC to a remote domain node.

See the [distributed chat cluster example](./examples/cluster) and the [custom remote routing example](./examples/customroute) for complete runnable cluster setups.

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

| Language / Runtime | Repository | Transports | Status |
| --- | --- | --- | --- |
| **Go** | [nano-client-go](https://github.com/nano-ecosystem/nano-client-go) | TCP, TLS 1.2+, WS/WSS | [![CI](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-go?sort=semver)](https://github.com/nano-ecosystem/nano-client-go/releases/latest) |
| **TypeScript / JavaScript** (Browser, Node.js, Bun, Cocos, WeChat) | [nano-client-ts](https://github.com/nano-ecosystem/nano-client-ts) | WebSocket / WSS | [![CI](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-ts?sort=semver)](https://github.com/nano-ecosystem/nano-client-ts/releases/latest) |
| **Python** (`asyncio`, 3.10+, zero deps) | [nano-client-python](https://github.com/nano-ecosystem/nano-client-python) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-python?sort=semver)](https://github.com/nano-ecosystem/nano-client-python/releases/latest) |
| **C# / .NET & Unity** (UPM) | [nano-client-csharp](https://github.com/nano-ecosystem/nano-client-csharp) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-csharp?sort=semver)](https://github.com/nano-ecosystem/nano-client-csharp/releases/latest) |
| **Rust** (`tokio` async) | [nano-client-rust](https://github.com/nano-ecosystem/nano-client-rust) | TCP | [![CI](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-rust?sort=semver)](https://github.com/nano-ecosystem/nano-client-rust/releases/latest) |

Legacy JavaScript SDKs: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client).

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
# or legacy network I/O benchmark:
make bench-io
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
