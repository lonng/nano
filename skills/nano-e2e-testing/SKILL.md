---
name: nano-e2e-testing
description: 'Write, run, and debug unit tests (-race with nanotest), benchmarks (make bench), Go fuzz targets (internal/framing, internal/message, internal/cli), containerized Docker Compose E2E tests (//go:build e2e), chaos failover tests, and concurrency stress tests in github.com/nano-ecosystem/nano. Use when adding test coverage, debugging cluster/session leaks, modifying tests/e2e/, running benchmarks/fuzzing, or troubleshooting CI failures.'
---

# Testing, Benchmarks, Fuzzing & Containerized E2E Suite in Nano

Nano verifies correctness across four layers: fast unit tests with `-race` and `nanotest`, micro-benchmarks (`make bench`) and Go fuzz targets (`internal/framing`, `internal/message`, `internal/cli`), build-tag compilation checks (`benchmark` and `e2e`), and 7 containerized Docker Compose E2E topologies covering unified transports, multi-edge clusters, chaos failover, and concurrency stress.

Resolve `references/` paths relative to this skill directory:
- [E2E Topologies, Client API & CI Matrix](references/e2e-topologies.md)

When working inside `nano-ecosystem/nano`, also see `tests/e2e/README.md` and `docs/dev/architecture-invariants.md`.

## Non-Negotiable Testing Rules

1. **Use `-count=1` for uncached `-race` runs (and `-count=N` for flake hunting).** Nano's global scheduler (`scheduler.Run()` / `scheduler.Close()`) is cleanly restartable across repeated test runs. `make test` passes `-count=1` to bypass Go's test cache and run every package under `-race`:
   ```bash
   go test -v -race -count=1 ./...
   ```
2. **Restore mutated `internal/env` globals in `t.Cleanup(...)`.** Many `nano.With*` options mutate package-level `env.*` variables. Unit tests that change them must snapshot and restore originals in `t.Cleanup`.
3. **Keep every Docker Compose host-mapped port strictly `< 32768`.** Linux GitHub Actions runners use `32768–60999` as their ephemeral port range. Use ports in the `24xxx` / `28xxx` range (never `34xxx` or higher) to prevent random bind collisions in CI.
4. **Enforce zero-leak assertions via `/stats`.** Stress and chaos tests must verify that after all test clients disconnect, every Edge and Domain node's `/stats` endpoint converges to:
   - `connections == 0`
   - `activeSessions == 0`
   - `schedulerQueueDepth == 0`
5. **Keep E2E tests isolated under `//go:build e2e`.** Never let default `go test ./...` require a running Docker daemon.
6. **Lint and vet E2E code explicitly.** Standard `go vet ./...` and `golangci-lint run ./...` skip build-tagged files. Always run `make vet`, `make lint`, and `make e2e-build`.

## Local Verification Commands

```bash
# Unit tests with race detector
make test                      # go test -v -race -count=1 ./...

# Micro-benchmarks & I/O benchmarks
make bench                     # go test -run=^$ -bench=. -benchmem ./...
make bench-io                  # go test -v -tags benchmark ./benchmark/io

# Go fuzz targets (wire framing, message decoding, nano.yaml manifest parser)
go test -fuzz=FuzzDecoderDecode -fuzztime=10s ./internal/framing
go test -fuzz=FuzzMessageDecode -fuzztime=10s ./internal/message
go test -fuzz=FuzzParseManifest -fuzztime=10s ./internal/cli

# Static analysis & compilation (including //go:build e2e)
make vet                       # go vet ./... && go vet -tags e2e ./tests/e2e
make lint                      # golangci-lint (default + --build-tags e2e)
make e2e-build                 # go test -tags e2e -c ./tests/e2e -o /dev/null

# Run individual Docker Compose E2E suites (requires Docker + Compose v2)
make e2e-unified-tcp-tls
make e2e-unified-hybrid
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster
make e2e-chaos
make e2e-stress
```

When Docker is unavailable locally, run `make vet`, `make lint`, `make test`, and `make e2e-build` locally, then let the 3 parallel E2E GitHub Actions workflows (`e2e-unified.yml` / `E2E Unified`, `e2e-cluster.yml`, `e2e-resilience.yml`) execute the live container suites on your PR.

## Adding a New Test Case

- **Fast handler/unit test**: Use `s, entity := nanotest.NewSession()` and `ctx := nanotest.NewRequestContext(s, mid, route, nil)` for fast, socket-free unit tests of 3-arg context handlers (assert returned `(*Resp, error)` or `entity.LastResponse()` / `entity.FindResponseByMID(mid)` / `entity.FindResponseByRoute(route)`).
- **Benchmarks & fuzz tests**: Add `Benchmark*` tests for hot paths (`internal/framing`, `internal/message`, `scheduler`, `group`, `cluster`) verified with `make bench`, and `Fuzz*` targets for any untrusted input decoder or parser.
- **Unified/cluster E2E test**: Reuse `tests/e2e/client` (`DialTCP`, `DialTCPTLS`, `DialWS`, `Request`, `Notify`, `WaitPush`, `WaitKick`, `SendRaw`) and `tests/e2e/app` roles (`unified`, `seed`, `edge`, `room`, `chat`) rather than creating ad-hoc binaries.
- **Chaos test**: Use `E2E_CHAOS_COMPOSE` to target the active compose file, inject faults (`docker compose kill` / `restart`), and assert both failover recovery and post-recovery zero leaks via `/stats`.
