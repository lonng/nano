# Repository Map

This document maps every directory and package in `github.com/nano-ecosystem/nano`, its ownership boundary, and how core Nano separates from the external [`nano-ecosystem`](https://github.com/nano-ecosystem) organization.

## Core vs Ecosystem Scope Boundary

Nano intentionally keeps `go.mod` minimal (Go standard library + `google.golang.org/grpc` + `google.golang.org/protobuf` + `github.com/gorilla/websocket`, plus `github.com/spf13/cobra` scoped exclusively to `cmd/nano` and `internal/cli`):

- **In `github.com/nano-ecosystem/nano` (Core)**: Wire protocol, transports (TCP, TLS, WebSocket, Hybrid TCP+WS, `cluster.Transport` interface), single-goroutine scheduler, `LocalScheduler`, `KeyedQueue`, component reflection & lifecycle, session & group management, Unified Node Architecture (`Unified` / `Seed` / `Edge` / `Domain`) + gRPC clustering, `cluster.Discovery` / `cluster.Metrics` extension interfaces, protobuf/JSON serializers, and the official Cobra-powered `nano` CLI (`cmd/nano`, `internal/cli`).
- **In [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem) (Ecosystem & Plugins)**: Third-party client SDKs (`nano-websocket-client`, `nano-egret-client`, .NET/Unity/TypeScript SDKs), external-dependency `cluster.Discovery` backends (etcd, Consul, NATS, Kubernetes), alternative `cluster.Transport` plugins (KCP, QUIC), `cluster.Metrics` exporters (Prometheus, OpenTelemetry), and extra `serialize.Serializer` implementations.

Do **not** add heavy external SDK dependencies (etcd, Consul, Prometheus, OpenTelemetry, Redis, etc.) to `nano-ecosystem/nano`'s `go.mod`. Expose clean interfaces in Core and place concrete third-party adapters in `nano-ecosystem`.

## Go Packages

### Public API Packages

| Package | Responsibility |
| --- | --- |
| `.` (`package nano`) | Top-level server lifecycle (`Listen`, `Shutdown`), functional `Option` builders (`options.go`), `Group` broadcast/multicast (`group.go`), and sentinel errors (`errors.go`) |
| `cluster` | Unified `Node` startup/shutdown & `Role()`, client `agent` read/write loops, TCP/TLS/WS/`HybridTransport` acceptors, gRPC `Seed` & `Member` RPC handlers, connection pooling (`connpool.go`), `Discovery` interface, `Metrics` hooks, and `/healthz` / `/readyz` / `/stats` HTTP server |
| `cluster/clusterpb` | Generated gRPC & Protobuf definitions (`proto/cluster.proto`) for inter-node registration, `HandleRequest`, `HandleNotify`, `HandlePush`, `HandleBatchPush`, `HandleSessionSync`, `HandleKick`, `SessionClosed`, and heartbeat RPCs |
| `component` | `Component` lifecycle interface (`Base`), `Components` hub, registration `Option`s (`WithName`, `WithNameFunc`, `WithSchedulerName`), and reflection-based handler discovery (`method.go`, `service.go`) |
| `session` | `Session` state & typed getters, `NetworkEntity` & optional capability interfaces (`Kicker`, `Syncer`, `BatchPusher`, `Caller`), sticky `Router`, and global `Lifetime` hooks (`OnClosed`, `OnBound`) |
| `scheduler` | Global single-goroutine event loop (`Sched`, `PushTask`, `Close`, `QueueLen`), timer wheel (`NewTimer`, `NewAfterTimer`, `NewCountTimer`), `LocalScheduler` interface, and generic `KeyedQueue[K]` |
| `pipeline` | Inbound/outbound `Pipeline` & `Channel` interceptors and around-style `Middleware` (`HandlerFunc`) |
| `serialize` | `Serializer` interface plus built-in `serialize/protobuf` (default) and `serialize/json` |
| `service` | Global connection counter and Snowflake session ID generator (`Connections`, `ResetNodeID`) |
| `mock` | In-memory `NetworkEntity` test double (`mock.NewNetworkEntity`) for fast handler unit tests |
| `cmd/nano` | Entrypoint for the official Cobra-powered `nano` CLI |

### Internal Packages (`internal/`)

| Package | Responsibility |
| --- | --- |
| `internal/packet` | 4-byte binary packet framing (`Handshake`, `HandshakeAck`, `Heartbeat`, `Data`, `Kick`) and max-size validation |
| `internal/codec` | Streaming TCP packet decoder/encoder over `internal/packet` |
| `internal/message` | Message encoding/decoding (`Request`, `Notify`, `Response`, `Push`), gzip/route dictionary compression, and `dictVersion` SHA-256 hashing |
| `internal/env` | Process-wide runtime configuration defaults mutated by `nano.With*` options before `Listen` |
| `internal/log` | Pluggable `Logger` interface and default standard-library logger |
| `internal/runtime` | Current running `cluster.Node` handle used internally during node operations |
| `internal/cli` | Cobra-powered `nano` CLI implementation (`init`, `template`, `add`, `dev`, `stats`, `proto`, `doctor`, `version`, `completion`, `nano.yaml` manifest parser/validator, embedded project templates) |

## Examples, Benchmarks & Tests

| Directory | Purpose |
| --- | --- |
| `examples/demo/chat` | Single-process Unified WebSocket chat room in ~100 lines of Go |
| `examples/demo/tadpole` | Real-time multiplayer browser demo |
| `examples/cluster` | Runnable multi-node Seed + Edge + Chat domain cluster with `Dockerfile` and `docker-compose.yml` |
| `examples/customerroute` | Custom remote shard routing example (`WithRemoteServiceRoute`) |
| `benchmark/io` | Network & serialization micro-benchmarks (`//go:build benchmark`) |
| `tests/integration_test.sh` | Local pre-PR verification script (`gofmt`, `vet`, `lint`, `build`, `-race` tests) |
| `tests/e2e` | Containerized E2E, chaos, and concurrency stress suite (`//go:build e2e`) — see [tests/e2e/README.md](../../tests/e2e/README.md) |

## Documentation, Website & CI

| Directory | Purpose |
| --- | --- |
| `README.md` | Canonical English repository overview |
| `docs/*.md` | 9 canonical English user guides (consumed directly by `website/` as single source of truth) |
| `docs/{zh-CN,zh-TW,ja,ko,es}/` | Native localized mirrors of `README.md` + all 9 guides (must stay in 100% parity with English) |
| `docs/images/`, `media/` | Light and dark vector SVG architecture and protocol diagrams (`*.svg` + `*-dark.svg`) |
| `docs/dev/` | Contributor engineering references (this directory; excluded from user docs collections) |
| `website/` | Astro 7 + Tailwind CSS v4 + Bun + Pagefind static documentation site deployed to [nanogg.dev](https://nanogg.dev) via Cloudflare Workers Static Assets |
| `.github/workflows/` | 6 GitHub Actions workflows running 12 parallel checks on every PR (`go.yml`, `website.yml`, `e2e-unified.yml`, `e2e-cluster.yml`, `e2e-resilience.yml`) plus `release.yml` for cross-platform `nano` CLI binaries |
