# Changelog

All notable changes to Nano are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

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

[v0.6.0]: https://github.com/lonng/nano/compare/v0.5.1...v0.6.0
[v0.5.1]: https://github.com/lonng/nano/releases/tag/v0.5.1
