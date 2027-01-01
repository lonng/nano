# Changelog

All notable changes to Nano are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [v0.9.0] - 2027-01-01

### Added

- **6-Language Idiomatic Documentation Suite (`docs/`)**:
  - Expanded canonical English documentation from 4 legacy guides to 8 audited, production-grade guides (`get_started.md`, `design_patterns.md`, `communication_protocol.md`, `route_compression.md`, `clustering.md`, `transports_and_security.md`, `observability_and_operations.md`, `configuration_reference.md`) with unified frontmatter and updated root `README.md` navigation (#178, #179).
  - Authored complete native technical documentation (`README.md` + all 8 guides) in 5 additional languages: Simplified Chinese (`docs/zh-CN/`), Traditional Chinese (`docs/zh-TW/`), Japanese (`docs/ja/`), Korean (`docs/ko/`), and Spanish (`docs/es/`) (#180, #181, #182, #183, #184).
- **Light/Dark Vector SVG Diagrams**:
  - Replaced all 8 legacy PNG protocol diagrams in `docs/images/` with crisp light and dark vector SVGs and added dark-surface companion `media/architecture-dark.svg` (#177).
- **Static Documentation Website (`website/` → `https://nano.lonng.org`)**:
  - Built an Astro + Tailwind CSS v4 + Shiki + Bun + Pagefind static website consuming `../docs/` and `../CHANGELOG.md` as a single source of truth across all 6 languages, with pre-paint System/Light/Dark switching, centered Pagefind full-text search modal (`⌘K` / `/`) with localized quick links and keyboard navigation, 48 raw `.md` endpoints, `/releases`, `/llms.txt`, `/llms-full.txt`, `/sitemap.xml`, and automated 6-locale parity & link checks (`bun run test`) (#185, #187).
  - Added `.github/workflows/website.yml`, `website/wrangler.jsonc`, and `Makefile` website targets (`website-dev`, `website-build`, `website-test`), deployed live to Cloudflare at `https://nano.lonng.org`, and linked it as the repository homepage (#186).

### Fixed

- Remapped E2E and `examples/cluster` Docker Compose host gate ports from `34590–34592` to `24590–24592` so bindings stay below Linux's default ephemeral port range (`32768–60999`) and never collide during CI runs (#176).

## [v0.8.0] - 2027-01-01

### Added

- **Multi-Transport E2E Client & Configurable Cluster Harness**:
  - Add reusable Go wire-protocol test client under `tests/e2e/client` supporting TCP, TCP+TLS, WebSocket (WS/WSS), custom handshake payloads, `500`/`501` handshake rejections, cached `dictVersion` route dictionaries (`WithDict`), heartbeats, `Request`/`Notify`/`WaitPush`/`WaitKick`, and raw framing (`SendRaw`) (#155, #158).
  - Add configurable `tests/e2e/app` test server binary supporting `standalone`, `master`, `gate`, `room`, and `chat` roles, multi-stage `tests/e2e/docker/Dockerfile`, and 5 topology Docker Compose specs (`standalone-tcp-tls`, `standalone-hybrid`, `cluster-minimal`, `cluster-sharded`, `cluster-chaos`) (#157, #158).
- **Containerized End-to-End, Chaos & Concurrency Test Suites (`//go:build e2e`)**:
  - Add standalone E2E suites (`tests/e2e/standalone_test.go`) covering raw TCP, native TCP+TLS 1.2+, `WithIPFilter`, `WithMaxConnections`, `WithHandshakeTimeout`, `WithSingleSession`, `Session.Kick`, `WithErrorHandler`, panic recovery, malformed/oversized frames, heartbeat eviction, single-port Hybrid TCP+WS, `501` version rejection, `dictVersion` caching, around middlewares, and TCP write coalescing (#158).
  - Add multi-node cluster and example smoke suites (`tests/e2e/cluster_test.go`, `tests/e2e/examples_cluster_test.go`) covering unique multi-gate Snowflake IDs, authentic `SessionID`/`UID`/`RemoteAddr` mirroring, `Session.Sync()`, synchronous `Session.Call`, `Session.RPC` error surfacing, backend-to-gate `Kick`, deterministic `WithCustomerRemoteServiceRoute` sharding, cross-gate `Group.Broadcast` (`HandleBatchPush`), `scheduler.KeyedQueue` serialization, and `examples/cluster` end-to-end verification (#159).
  - Add container-level chaos & fault-recovery suite (`tests/e2e/chaos_test.go`) covering backend `docker kill` failover and sticky router invalidation, backend restart & rejoin, master restart heartbeat self-healing without dropping active clients, and gate `SIGTERM` graceful drain (#160).
  - Add multi-gate concurrency stress, churn & zero-leak verification suite (`tests/e2e/stress_test.go`) asserting zero crashes and zero leaked connections/sessions/queue depth across all nodes via `/stats` (#161).
- **Modernized Examples & Developer Tooling**:
  - Modernize `examples/cluster` and `examples/customerroute` with container-friendly CLI flags and environment variables, `v0.7.0` runtime features (`WithMiddleware`, `WithErrorHandler`, `WithHealthAddr`, `WithHybridTransport`, `Session.Sync()`), `examples/cluster/Dockerfile`, and `examples/cluster/docker-compose.yml` (#156).
  - Add `tests/e2e/README.md` and `Makefile` targets (`make e2e-*`, `make e2e`, `make e2e-build`) (#162).

### Changed

- Split GitHub Actions CI into 4 parallel workflows running 10 concurrent jobs: `.github/workflows/go.yml` (`Lint`, `Unit Tests (-race)`, `Build & Verify Examples/Tags`), `.github/workflows/e2e-standalone.yml`, `.github/workflows/e2e-cluster.yml`, and `.github/workflows/e2e-resilience.yml` (with nightly schedule and automatic container log artifact upload on failure) (#158, #159, #160, #161, #162).

### Fixed

- Avoid calling `log.Fatalf` when `grpc.Server.Serve` returns `grpc.ErrServerStopped` during rapid node shutdown (#155).
- Register `clusterpb.MasterServer` and initialize master cluster state before launching `grpc.Server.Serve` to eliminate startup `RegisterService after Serve` races (#158).
- Cascade `SessionClosed` from backend nodes to downstream routed peers in `s.Router()` to prevent multi-hop session leaks on client disconnect (#159).
- Gracefully drain active client sessions and deliver `SessionClosed` to visited backends during `Node.Shutdown()` before closing the outbound RPC pool (#160).
- Record newly registering cluster members atomically before releasing the master lock to eliminate concurrent startup registration races, deduplicate `addRemoteService` entries by `ServiceAddr`, and continue notifying surviving peers when an unreachable peer fails during `Register`/`Unregister` (#160).

## [v0.7.0] - 2026-12-31

### Added

- **Protocol & Session Lifecycle**:
  - Implement server-initiated `packet.Kick` delivery via `session.Kicker` and `(*session.Session).Kick(reason string) error`, including cluster forwarding from backend nodes to the originating gate node and `mock.NetworkEntity.Kick` (#132).
  - Add UID session indexing (`Node.SessionsByUID`, `Node.KickByUID`), `session.Lifetime.OnBound`, and `nano.WithSingleSession` to kick stale sessions on duplicate login (#136).
  - Enhance client handshake negotiation with `nano.WithHandshakeHandler` (custom `"user"` payload), `cluster.HandshakeError` (explicit `500`/`501` rejection packets), and SHA-256 `dictVersion` route dictionary caching (#138).
- **Cluster Consistency & Messaging**:
  - Propagate authentic gate `SessionID`, bound `UID`, and client `RemoteAddr` to backend sessions, plus explicit backend-to-gate synchronization via `(*session.Session).Sync()` and `Member.SyncSession` (#134).
  - Add session-scoped synchronous request-response RPC via `session.Caller`, `(*session.Session).Call(ctx, route, req, resp) error`, and `Member.HandleCall` (#139).
  - Add cross-gate batch fan-out (`Member.HandleBatchPush`, `session.BatchPusher`) so `nano.Group.Broadcast` and `Multicast` issue a single RPC per gate node, plus optional TCP write coalescing via `nano.WithWriteFlushInterval` (#137).
- **Runtime Reliability, Transports & Extensibility**:
  - Add `nano.WithErrorHandler` and panic recovery across both the global scheduler and custom `LocalScheduler` implementations (#133).
  - Add around-style handler middlewares (`pipeline.HandlerFunc`, `pipeline.Middleware`, `nano.WithMiddleware`) and configurable outbound buffer capacity (`nano.WithWriteBacklog`) (#136).
  - Add transport governance options (`nano.WithMaxConnections`, `nano.WithHandshakeTimeout`, `nano.WithIPFilter`), native TCP TLS 1.2+ support, and live `service.Connections` tracking (#135).
  - Add optional single-port TCP + WebSocket multiplexing via `nano.WithHybridTransport` (#140).
  - Add generic per-key serial task queue `scheduler.KeyedQueue[K comparable]` with context cancellation, panic isolation, and automatic idle-lane reclamation (#141).
  - Add pluggable `cluster.Transport` (`nano.WithTransport`) with graceful client listener shutdown (#142).
  - Add zero-dependency `cluster.Metrics` / `cluster.MetricsHooks` (`nano.WithMetrics`), `scheduler.QueueLen()`, `Node.Stats()`, and Kubernetes-ready `/healthz`, `/readyz`, and `/stats` endpoints via `nano.WithHealthAddr` (#143).
  - Add pluggable `cluster.Discovery` (`nano.WithDiscovery`) for external service registries (such as etcd, Consul, NATS, or Kubernetes) while preserving the built-in Master node as the default (#144).

### Changed

- Replace the legacy README diagram with a vector-native architecture diagram (`media/architecture.svg`) (#130).
- Scope `SessionClosed` notifications on client disconnect to backend nodes actually visited by the session instead of broadcasting to every cluster member (#134).
- Bound all inter-node cluster gRPC calls with a configurable context deadline (`nano.WithRPCTimeout`, default 10s) (#134).

### Fixed

- Automatically invalidate stale sticky `session.Router` bindings across active sessions when a cluster member leaves (`DelMember`) (#134).
- Surface routing and transport errors from `(*session.Session).RPC` instead of silently returning `nil` (#139).
- Avoid defaulting nodes configured with `nano.WithDiscovery` into singleton client-listening mode when `ClientAddr` is unset.

## [v0.6.0] - 2026-12-31

### Added

- Add `nano.WithTLSConfig` alongside the backward-compatible `nano.WithTSLConfig` option (#123).
- Add package-level Go doc comments (`doc.go`) and complete exported symbol documentation across all packages (#123).
- Add `.golangci.yml` (v2) with `misspell` and `unconvert` enabled, plus `gofmt` verification in GitHub Actions CI (#123).
- Add unit tests for `component`, `pipeline`, `group`, `session`, `scheduler`, `internal/codec`, and `internal/message` (#123).
- Add a complete [Design Patterns](./docs/design_patterns.md) guide and runnable `./tests/integration_test.sh` verification script (#126, #127).

### Changed

- Upgrade Go module version from Go 1.12 to Go 1.26.0 and update all dependencies (`google.golang.org/grpc` v1.86.0, `google.golang.org/protobuf` v1.36.12, `github.com/gorilla/websocket` v1.5.3, `github.com/google/uuid` v1.6.0, `golang.org/x/net` v0.65.0, `golang.org/x/sys` v0.51.0) (#122).
- Modernize GitHub Actions CI (`actions/checkout@v4`, `actions/setup-go@v5`, `go vet`, `go build`, `go test -race`, benchmark build verification) and `Makefile` (#122).
- Rename the default branch from `master` to `main` and update workflow triggers and repository links (#124).
- Modernize codebase idioms (`any`, `reflect.Pointer`, `reflect.PointerTo`, `math/rand/v2`, `b.Loop()`, `grpc.NewClient`) and replace legacy `pingcap/check` and `pingcap/errors` dependencies with standard library packages (#123).
- Rewrite `README.md`, `docs/`, `CONTRIBUTING.md`, `MAINTAINERS.md`, `.github/` templates, and all example documentation and UI text in idiomatic native English; remove legacy Chinese duplicate docs (#125, #126, #127, #128).

### Fixed

- Fix fragmented packet decoding for payloads shorter than the 4-byte packet header (#121).
- Remove local sessions from cluster `Node` on client disconnect to prevent memory leaks (#120).
- Fix concurrency races in `Group.Close()`, `scheduler/timer.go`, `agent.lastAt`, `cluster` membership snapshots, and `session.Lifetime` / `Session.Clear()` / `Session.State()` (#123).
- Guard `nano.Shutdown()` and `benchmark/io.Connector.Close()` with `sync.Once`, stop master heartbeat goroutines, and close gRPC connection pools on `Node.Shutdown()` (#123).
- Guard `internal/message.Decode` against out-of-bounds reads on truncated compressed routes and unterminated varint message IDs (#123).
- Replace deprecated `grpc.WithInsecure()` with `grpc.WithTransportCredentials(insecure.NewCredentials())` (#122).

## [v0.5.1]

- Support deleting sticky route bindings via `session.Router.Delete` (#100).
- Expose custom remote service routing (`nano.WithCustomerRemoteServiceRoute`) and Snowflake session IDs.
- Maintain heartbeats between cluster members (#91).

[v0.9.0]: https://github.com/lonng/nano/compare/v0.8.0...v0.9.0
[v0.8.0]: https://github.com/lonng/nano/compare/v0.7.0...v0.8.0
[v0.7.0]: https://github.com/lonng/nano/compare/v0.6.0...v0.7.0
[v0.6.0]: https://github.com/lonng/nano/compare/v0.5.1...v0.6.0
[v0.5.1]: https://github.com/lonng/nano/releases/tag/v0.5.1
