# Repository Map

This document maps every directory and package in `github.com/nano-ecosystem/nano`, its ownership boundary, and how core Nano separates from the external [`nano-ecosystem`](https://github.com/nano-ecosystem) organization.

## Core vs Ecosystem Scope Boundary

Nano intentionally keeps `go.mod` minimal (Go standard library + `google.golang.org/grpc` + `google.golang.org/protobuf` + `github.com/gorilla/websocket` + `github.com/bwmarrin/snowflake` + `github.com/google/uuid`, plus `github.com/spf13/cobra` scoped exclusively to `cmd/nano` and `internal/cli` — zero `urfave/cli`):

- **In `github.com/nano-ecosystem/nano` (Core)**: Wire protocol (`internal/packet`, `internal/framing`, `internal/message`), transports (TCP, TLS, WebSocket, Hybrid TCP+WS, `cluster.Transport` interface), restartable global `scheduler` + `Lane`, `KeyedQueue[K]`, `Actor[K, S]`, and `Async`/`Result[T]`, component reflection & `SessionCloser`, session & group management (`session.Connections`, `s.Context()`, `s.SyncIfDirty()`), Unified Node Architecture (`Unified` / `Seed` / `Edge` / `Domain`) + gRPC clustering, `cluster.Discovery` / `cluster.Metrics` extension interfaces, `codec` (`codec.Protobuf()`, `codec.JSON()`), `nanotest`, and the official Cobra-powered `nano` CLI (`cmd/nano`, `internal/cli`).
- **In [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem) (Ecosystem & Plugins)**: Official multi-language client SDKs (`nano-client-go`, `nano-client-ts`, `nano-client-python`, `nano-client-csharp`, `nano-client-rust`, plus legacy `nano-websocket-client` and `nano-egret-client`), external-dependency `cluster.Discovery` backends (etcd, Consul, NATS, Kubernetes), alternative `cluster.Transport` plugins (KCP, QUIC), `cluster.Metrics` exporters (Prometheus, OpenTelemetry), and extra `codec.Codec` implementations.

Do **not** add heavy external SDK dependencies (etcd, Consul, Prometheus, OpenTelemetry, Redis, etc.) to `nano-ecosystem/nano`'s `go.mod`. Expose clean interfaces in Core and place concrete third-party adapters in `nano-ecosystem`.

## Go Packages

### Public API Packages

| Package | Responsibility |
| --- | --- |
| `.` (`package nano`) | Top-level server lifecycle (`nano.go`: `Listen`, `Shutdown`), normalized functional `Option` builders (`options.go`: `WithCodec`, `WithRegistry`, `WithComponent`, `WithDebug()`, `WithWebSocket()`, `WithHybridTransport()`, `WithCheckOrigin`, `WithTLS`, `WithOnMemberRemoved`, `WithErrorHandler`, `WithLogger(nano.Logger)`, etc.; zero redundant `Async`/`Call` wrappers), `Group` broadcast/multicast (`group.go`), and sentinel errors (`errors.go`) |
| `cluster` | Unified `Node` startup/shutdown & `Role()`, client `agent` read/write loops, TCP/TLS/WS/`HybridTransport` acceptors, gRPC `Seed` & `Member` RPC handlers, connection pooling (`connpool.go`), `Discovery` interface, `Metrics` hooks, and `/healthz` / `/readyz` / `/stats` HTTP server |
| `cluster/clusterpb` | Generated gRPC & Protobuf definitions (`proto/cluster.proto`) for inter-node registration, `HandleRequest`, `HandleNotify`, `HandlePush`, `HandleBatchPush`, `HandleSessionSync`, `HandleKick`, `SessionClosed`, and heartbeat RPCs |
| `component` | `Component` lifecycle interface (`Base`), `SessionCloser` (`OnSessionClosed`), `Registry` (`NewRegistry`), registration `Option`s (`WithName`, `WithNameFunc`, `WithDedicatedScheduler`, `WithUIDScheduler`, `WithSessionScheduler`, `WithKeyedScheduler`, `WithConcurrent`, `WithSchedulerResolver`), and canonical 3-arg handler discovery (`method.go`, `service.go`) |
| `session` | `Session` state & typed getters, `Context()` cancellation, immutable request `ctx` (`Respond(ctx, v)`, `FromContext`, `MIDFromContext`, `RouteFromContext`), dirty-tracked `Sync()` / `SyncIfDirty()`, location-transparent `Call(ctx, route, req, &resp)` & `Notify`, global connection counter & Snowflake IDs (`Connections`, `ResetNodeID`; replaces removed `service/`), `NetworkEntity` & capability interfaces (`Kicker`, `Syncer`, `BatchPusher`, `Caller`), sticky `Router`, and global `Lifetime` hooks (`OnClosed`, `OnBound`) |
| `scheduler` | Restartable global single-goroutine event loop (`Run`, `Close`, `Post`, `QueueLen`, `Global`, `Concurrent`), timer wheel (`Every`, `Repeat`, `After`, `ScheduleCondition`), dedicated serial `Lane`, generic `KeyedQueue[K]`, entity `Actor[K, S]`, and typed `Async`/`Result[T]` (`Then`, `ThenMap`, `Await`) |
| `pipeline` | Inbound/outbound `Pipeline` & `Channel` interceptors and around-style `Middleware` with context-aware `HandlerFunc` (`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`) |
| `codec` | `Codec` (`Marshaler` + `Unmarshaler`) interface plus built-in `codec.Protobuf()` (default) and `codec.JSON()` (replaces removed `serialize/`) |
| `nanotest` | In-memory `NetworkEntity` test double (`nanotest.NewSession()`, `nanotest.NewRequestContext(...)`, `nanotest.NewNetworkEntity()`) for fast, race-free handler unit tests (replaces removed `mock/`) |
| `cmd/nano` | Entrypoint for the official Cobra-powered `nano` CLI |

### Internal Packages (`internal/`)

| Package | Responsibility |
| --- | --- |
| `internal/packet` | 4-byte binary packet framing (`Handshake`, `HandshakeAck`, `Heartbeat`, `Data`, `Kick`) and max-size validation |
| `internal/framing` | Streaming TCP packet decoder/encoder over `internal/packet` (renamed from `internal/codec`; includes benchmarks & `FuzzDecoderDecode`) |
| `internal/message` | Message encoding/decoding (`Request`, `Notify`, `Response`, `Push`), route dictionary compression, `dictVersion` SHA-256 hashing, benchmarks & `FuzzMessageDecode` |
| `internal/env` | Process-wide runtime configuration defaults mutated by `nano.With*` options before `Listen` |
| `internal/log` | Pluggable `Logger` interface and default standard-library logger |
| `internal/runtime` | Current running `cluster.Node` handle used internally during node operations |
| `internal/cli` | Cobra-powered `nano` CLI implementation (`init`, `template`, `add`, `dev`, `stats`, `proto`, `doctor`, `version`, `completion`, `nano.yaml` manifest parser/validator with `FuzzParseManifest`, embedded project templates) |

## Examples, Benchmarks & Tests

| Directory | Purpose |
| --- | --- |
| `examples/demo/chat` | Single-process Unified WebSocket chat room in ~150 lines of Go |
| `examples/demo/tadpole` | Real-time multiplayer browser demo |
| `examples/cluster` | Runnable multi-node Seed + Edge + Chat domain cluster with `Dockerfile` and `docker-compose.yml` |
| `examples/customroute` | Custom remote shard routing example (`WithRemoteServiceRoute`; renamed from `examples/customerroute`) |
| `benchmark/io` | Network & serialization I/O benchmarks (`make bench-io`, `//go:build benchmark`); hot-path package micro-benchmarks run via `make bench` (`cluster`, `scheduler`, `internal/framing`, `internal/message`, `group_bench_test.go`) |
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
