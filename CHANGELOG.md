# Changelog

All notable changes to Nano are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [v0.12.0] - 2027-01-01

Final pre-1.0 architecture, concurrency, naming, GoDoc, testing, performance, and dependency hardening release ahead of `v1.0.0` GA (#241).

### Added

- **Pit-of-Success Concurrency Model & Location-Transparent Calls (#242, #250)**:
  - Canonical 3-argument component handler signatures (`func (*Comp) M(ctx context.Context, s *session.Session, req *Req | []byte) (*Resp | []byte, error)` and `error`) with automatic response sending using an immutable message ID carried in `ctx`.
  - Immutable request context helpers (`session.WithRequestContext`, `session.FromContext`, `session.MIDFromContext`, `session.RouteFromContext`), safe single-reply `s.Respond(ctx, v)` guarded by `session.ErrReplyAlreadySent` and `session.ErrNoRequestMID`, and session-scoped `s.Context()` auto-canceled on `Close()`, `Kick()`, and `Lifetime.Close()`.
  - Component-bound 4-tier schedulers: restartable default `scheduler.Global()`, dedicated single-goroutine `scheduler.Lane` (`component.WithDedicatedScheduler()`), keyed serial lanes (`component.WithKeyedScheduler(fn)`, `component.WithUIDScheduler()`, `component.WithSessionScheduler()`), stateless `component.WithConcurrent()`, and `component.WithSchedulerResolver(fn)`.
  - Generic 2-step async futures (`scheduler.Async[T](ctx, fn) *scheduler.Result[T]` with `.Await(ctx)`, same-lane `.Then(fn)`, and `scheduler.ThenMap[T, U]`) and lock-free keyed state containers (`scheduler.Actor[K, S]` with `NewActor`, same-lane re-entrant `scheduler.Do`, `Exec`, `Post`, `Delete`, `After`, `Every`, `Close`).
  - Location-transparent `s.Call(ctx, route, req, &resp)`: local calls dispatch onto the target component's scheduler lane (running inline automatically on same-lane calls to prevent self-deadlock), while remote calls forward transparently over gRPC.
  - Same-lane disconnect cleanup via `component.SessionCloser` (`OnSessionClosed(s *session.Session)`) and automatic dirty-session synchronization (`Session.SyncIfDirty()` / `MarkClean()`) after Domain handlers complete.
- **Production GoDoc & Runnable Examples (#245, #251)**:
  - Added dedicated `doc.go` guides for all 8 public packages (`nano`, `cluster`, `codec`, `component`, `nanotest`, `pipeline`, `scheduler`, `session`) and 10 compiled & executed `Example*` tests verified by `go test`.
- **Fuzz Testing & Reproducible Benchmark Suite (#246, #252)**:
  - Added native Go fuzz targets (`FuzzDecoderDecode` in `internal/framing`, `FuzzMessageDecode` in `internal/message`, `FuzzParseManifest` in `internal/cli`) and a reproducible `make bench` micro-benchmark suite across framing, message encoding, scheduler, cluster dispatch/calls, and `Group` broadcasting.

### Changed

- **v1.0 Package Layout & Effective Go Naming (Breaking) (#243, #244, #249, #254)**:
  - Replaced `serialize/json` and `serialize/protobuf` with cohesive package `codec` (`codec.Protobuf()` default, `codec.JSON()`, `nano.WithCodec`).
  - Renamed `mock/` → `nanotest/` (adding `nanotest.NewRequestContext`), `internal/codec/` → `internal/framing/`, `interface.go` → `nano.go`, `examples/customerroute/` → `examples/customroute/`; folded `service/` into `session/` (`session.Connections`, `session.ResetNodeID`); exported `nano.Logger`.
  - Kept root `package nano` minimal (no redundant async/call wrappers); normalized options (`WithCodec`, `WithRegistry`, `WithComponent`, `WithDebug()`, `WithWebSocket()`, `WithHybridTransport()`, `WithCheckOrigin`, `WithTLS`, `WithOnMemberRemoved`, context-aware `WithErrorHandler`), session methods (`Notify`, `Has`, `Delete`, `ErrInvalidUID`), scheduler API (`Run`, `Post`, `Every`, `After`, `Repeat`, `ScheduleCondition`, `SetTimerPrecision`), component API (`Registry`, `Entry`), context-aware `pipeline.HandlerFunc(ctx, s, msg)`, and cluster names (`Handler`, `ErrSessionClosed`, `ErrSendBufferFull`).
  - Removed `LastMID()`, `Response(v)`, and `ResponseMID(mid, v)` from `session.Session` public API in favor of return-value handlers and `s.Respond(ctx, v)`.
- **Hot-Path Performance Optimizations (#247, #253)**:
  - `Group.Broadcast` (100 sessions): **-62.7% latency**, **-98.6% memory** (`102 → 2 allocs/op`) via single payload boxing and pooled target slices.
  - `framing.Decoder.Decode` (16-packet batch): **-28.4% latency**, **`21 → 2 allocs/op`** via inline 3-byte framing and chunked packet allocation.
  - `scheduler.KeyedQueue.Submit` & `Actor.Exec`: **-11.6% / -28.7% latency**, **-76.7% / -66.0% memory** via pooled tasks/lanes, string-key lane fast path, and direct `Exec`.
  - `cluster.Handler` dispatch & local `Call`: reduced per-request allocations and clock overhead on empty middleware/metrics fast paths.
- **Lean Dependencies & Complete 6-Locale Documentation Sync (#248, #254)**:
  - Migrated `examples/cluster`, `examples/customroute`, and `examples/demo/tadpole` from legacy `github.com/urfave/cli` to `github.com/spf13/cobra`, dropping `urfave/cli`, `go-md2man/v2`, and `russross/blackfriday/v2` from `go.mod` (6 minimal direct Go dependencies remain).
  - Upgraded `astro` (`7.5.2 → 7.5.8`) in `website/`.
  - Synced `README.md`, all 9 guides across all 6 locales (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`), `AGENTS.md`, `docs/dev/*`, all 6 Agent Skills, and `https://nanogg.dev`.
  - Bumped `nano.Version` to `0.12.0` and updated homepage release badges across all 6 locales.

### Fixed

- Permanently fixed the intermittent `TestClientTCPTLSAndHandshakeRejection` CI flake by draining any buffered handshake result in `tests/e2e/client/client.go` before returning `ErrClosed` when the server closes the connection immediately after a handshake rejection (#246, #252).
- Fixed `scheduler.Close()` to reset internal shutdown channels so `scheduler.Run()` can be restarted cleanly across test runs without dropping queued tasks (#242, #250).

## [v0.11.0] - 2027-01-01

### Added

- **Official Cobra-Powered `nano` CLI (`cmd/nano`, `internal/cli`)**:
  - Built the official `nano` CLI on `github.com/spf13/cobra` (`v1.10.2`), scoped strictly to `cmd/nano` and `internal/cli`, with POSIX short flags (`-t`, `-m`, `-s`, `-r`, `-d`, `-o`, `-f`, `-w`), arbitrary flag placement, and built-in shell completion (`nano completion bash|zsh|fish|powershell`) (#221, #238).
  - Implemented `nano.yaml` project manifest parsing/validation, `nano doctor [--json]` environment diagnostics, and `nano version [--json]` build metadata (#221).
  - Implemented `nano init` multi-template scaffolding (`unified`, `cluster`, `ws-chat` with embedded CI-verified templates, serializer selection, optional AI guidance) and `nano template list` / `export` customization (#222, #236).
  - Implemented `nano add component` (`component.Base` + handler + unit test), `nano add node --role seed|edge|domain` (generating node entrypoints and updating `nano.yaml`), and `nano proto` (`protoc-gen-go` + optional `protoc-gen-go-grpc`) (#223, #236).
  - Implemented `nano dev` local multi-node cluster orchestrator with automatic `NANO_SEED_ADDR` injection, `/readyz` readiness gating, debounced Go file watching & hot reload, and reverse-dependency graceful shutdown (`edge`/`unified` → `domain` → `seed`) (#224, #236).
  - Implemented `nano stats` live topology inspector polling `/healthz`, `/readyz`, and `/stats` across `nano.yaml` nodes or explicit addresses with live node `role`, `--watch` refresh, and `--json` output (#225, #236).
  - Added CI `CLI Scaffold & Cross-Compile E2E` verification in `.github/workflows/go.yml`, `Makefile` targets (`make cli`, `make cli-install`), and `.github/workflows/release.yml` publishing 6-platform (`darwin`/`linux`/`windows` × `amd64`/`arm64`) prebuilt archives + SHA-256 `checksums.txt` on tagged releases (#226).
- **Unified Node Architecture (`Unified`, `Seed`, `Edge`, `Domain`)**:
  - Introduced explicit `cluster.NodeRole` constants (`RoleUnified`, `RoleSeed`, `RoleEdge`, `RoleDomain`), `Node.Role()`, and live `Role` reporting in `cluster.StatsSnapshot` (`/stats`) (#234).
- **6-Language CLI Guide & Refreshed Architecture Suite**:
  - Added the 9th canonical guide `docs/cli.md` and native mirrors across all 6 languages (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`) (#227, #237, #238).
  - Refreshed light/dark architecture SVGs (`media/architecture.svg`, `media/architecture-dark.svg`), all 60 canonical/localized documentation files, `website/` (`https://nanogg.dev`), `AGENTS.md`, `docs/dev/*`, and all 6 Agent Skills for the Unified Node Architecture and Cobra CLI (#227, #237, #238).

### Changed

- **Pre-1.0 Unified API & Cluster Protocol Normalization (Breaking)**:
  - Unified cluster roles and option naming around the **Unified Node Architecture** (`Unified`, `Seed`, `Edge`, `Domain`), replacing legacy `Master`/`Gate`/`Backend`/`Standalone` terminology across public Go APIs, protobuf schema, examples, E2E suites, CLI, and docs (#220, #234, #235, #236, #237):
    - `WithMaster()` → `WithSeed()`, `WithAdvertiseAddr(...)` → `WithSeedAddr(...)`, `cluster.Options.IsMaster`/`AdvertiseAddr` → `IsSeed`/`SeedAddr`
    - `WithTSLConfig` → `WithTLSConfig`, `WithIsWebsocket` → `WithWebSocket`, `WithCustomerRemoteServiceRoute` → `WithRemoteServiceRoute`, `WithUnregisterCallback` → `WithOnMemberRemoved`, `WithGrpcOptions` → `WithGRPCOptions`, `WithSnowflakeNodeID` → `WithNodeID`, `service.SetSnowflakeNodeID` → `service.ResetNodeID`
    - `clusterpb`: `service Master` → `service Seed`, `gateAddr` → `edgeAddr`, `UnregisterRequest.serviceAddr` → `addr` (regenerated via `make proto`)
  - Migrated `examples/cluster` (`seed`/`edge`/`chat`), `examples/customerroute`, and containerized E2E suites (`tests/e2e/unified_test.go`, `compose.unified-*.yml`, `.github/workflows/e2e-unified.yml`, `Makefile` `e2e-unified-*` targets) to the unified APIs (#235).
- Updated `nano.VERSION` to `0.11.0` and refreshed homepage release badges across all 6 locales.

### Fixed

- Render full GFM Markdown (headings, bold, inline code, nested lists, code blocks, and auto-linked GitHub `#issue`/`#pr` references) on `/releases` and `/{locale}/releases` pages in `website/` instead of plain-text list items (#239).

## [v0.10.0] - 2027-01-01

### Added

- **AI-Native & Agent-Ready Repository Architecture**:
  - Added concise root AI entry points (`AGENTS.md`, `CLAUDE.md` importing `@AGENTS.md`, `.github/copilot-instructions.md`) with architecture overview, Core vs `nano-ecosystem` dependency boundary, full Skills and `docs/dev/` indexes, engineering invariants, and verification commands, plus linked AI guidance in `CONTRIBUTING.md` (#202).
  - Added modular contributor engineering references under `docs/dev/` (`README.md`, `repository-map.md`, `architecture-invariants.md`, `workflow.md`) intentionally separated from the user-facing `docs/*.md` guide collection (#197).
  - Added 6 reusable Agent Skills under `skills/` following the open `SKILL.md` + `references/` format, plus `skills/README.md` (`npx skills add nano-ecosystem/nano`):
    - Application development: `nano-app-dev` and `nano-cluster-architect` (#198)
    - Contributor workflows: `nano-pr-author` and `nano-issue-author`, alongside refreshed `.github/pull_request_template.md` and `.github/ISSUE_TEMPLATE/` (including `config.yml`) (#199)
    - Testing & docs maintenance: `nano-e2e-testing` and `nano-docs-sync` (#200)
  - Exposed machine-readable AI discovery endpoints on `https://nanogg.dev`: `/agents.md`, `/skills.json`, `/skills/<name>.md`, and upgraded `/llms.txt` (#203).
  - Added concise **AI & Agent Support** sections across all 6 README locales (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`) (#203).
  - Extended CI validation (`website/tests/site.test.ts`) to automatically verify root AI entry points, YAML frontmatter & index parity for every skill, zero broken relative links across `AGENTS.md`, `CONTRIBUTING.md`, `docs/dev/`, and `skills/`, and built AI endpoints (#203).
- **Nano Ecosystem Integration (`github.com/nano-ecosystem`)**:
  - Documented `https://github.com/nano-ecosystem` across all 6 READMEs, `clustering.md` (`cluster.Discovery`), `transports_and_security.md` (`cluster.Transport`), `observability_and_operations.md` (`cluster.Metrics`), website footer, and AI scope guides (#201).
  - Established organization-wide profile (`nano-ecosystem/.github`), security policy, and code of conduct alongside transferring `nano` and `nanoserver` to the `nano-ecosystem` organization (#204, #207).

### Changed

- **Go Module & Organization Migration (`github.com/nano-ecosystem/nano`)**:
  - Migrated `go.mod` module path and all Go imports across core packages, tests, benchmarks, `examples/`, `tests/e2e/`, 6-language docs, Agent Skills, and `website/` from `github.com/lonng/nano` to `github.com/nano-ecosystem/nano` (#209).
- **Official Website Domain (`https://nanogg.dev`)**:
  - Migrated `website/` (`wrangler.jsonc`, `astro.config.mjs`, `src/lib/site.ts`, tests) and all active repository/documentation links from `nano.lonng.org` to `https://nanogg.dev` and released the legacy `nano.lonng.org` DNS route (#208).
- Updated `nano.VERSION` to `0.10.0` and refreshed homepage release badges across all 6 locales.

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

[v0.11.0]: https://github.com/nano-ecosystem/nano/compare/v0.10.0...v0.11.0
[v0.10.0]: https://github.com/nano-ecosystem/nano/compare/v0.9.0...v0.10.0
[v0.9.0]: https://github.com/nano-ecosystem/nano/compare/v0.8.0...v0.9.0
[v0.8.0]: https://github.com/nano-ecosystem/nano/compare/v0.7.0...v0.8.0
[v0.7.0]: https://github.com/nano-ecosystem/nano/compare/v0.6.0...v0.7.0
[v0.6.0]: https://github.com/nano-ecosystem/nano/compare/v0.5.1...v0.6.0
[v0.5.1]: https://github.com/nano-ecosystem/nano/releases/tag/v0.5.1
