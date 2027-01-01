---
name: nano-e2e-testing
description: 'Write, run, and debug unit tests (-race), containerized Docker Compose E2E tests (//go:build e2e), chaos failover tests, and concurrency stress tests in github.com/nano-ecosystem/nano. Use when adding test coverage, debugging cluster/session leaks, modifying tests/e2e/, or troubleshooting CI failures.'
---

# Testing & Containerized E2E Suite in Nano

Nano verifies correctness across three layers: fast unit tests with `-race`, build-tag compilation checks (`benchmark` and `e2e`), and 7 containerized Docker Compose E2E topologies covering standalone transports, multi-gate clusters, chaos failover, and concurrency stress.

Resolve `references/` paths relative to this skill directory:
- [E2E Topologies, Client API & CI Matrix](references/e2e-topologies.md)

When working inside `nano-ecosystem/nano`, also see `tests/e2e/README.md` and `docs/dev/architecture-invariants.md`.

## Non-Negotiable Testing Rules

1. **Always pass `-count=1` to `go test ./...`.** `cluster/node_test.go` (`TestNodeStartup`) closes Nano's package-level one-shot `scheduler` channel (`chDie`). Passing `-count > 1` across `./cluster` fails on the second iteration. Always run:
   ```bash
   go test -v -race -count=1 ./...
   ```
2. **Restore mutated `internal/env` globals in `t.Cleanup(...)`.** Many `nano.With*` options mutate package-level `env.*` variables. Unit tests that change them must snapshot and restore originals in `t.Cleanup`.
3. **Keep every Docker Compose host-mapped port strictly `< 32768`.** Linux GitHub Actions runners use `32768–60999` as their ephemeral port range. Use ports in the `24xxx` / `28xxx` range (never `34xxx` or higher) to prevent random bind collisions in CI.
4. **Enforce zero-leak assertions via `/stats`.** Stress and chaos tests must verify that after all test clients disconnect, every Gate and Backend node's `/stats` endpoint converges to:
   - `connections == 0`
   - `activeSessions == 0`
   - `schedulerQueueDepth == 0`
5. **Keep E2E tests isolated under `//go:build e2e`.** Never let default `go test ./...` require a running Docker daemon.
6. **Lint and vet E2E code explicitly.** Standard `go vet ./...` and `golangci-lint run ./...` skip build-tagged files. Always run `make vet`, `make lint`, and `make e2e-build`.

## Local Verification Commands

```bash
# Unit tests with race detector
make test                      # go test -v -race -count=1 ./...

# Static analysis & compilation (including //go:build e2e)
make vet                       # go vet ./... && go vet -tags e2e ./tests/e2e
make lint                      # golangci-lint (default + --build-tags e2e)
make e2e-build                 # go test -tags e2e -c ./tests/e2e -o /dev/null

# Run individual Docker Compose E2E suites (requires Docker + Compose v2)
make e2e-standalone-tcp-tls
make e2e-standalone-hybrid
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster
make e2e-chaos
make e2e-stress
```

When Docker is unavailable locally, run `make vet`, `make lint`, `make test`, and `make e2e-build` locally, then let the 3 parallel E2E GitHub Actions workflows (`e2e-standalone.yml`, `e2e-cluster.yml`, `e2e-resilience.yml`) execute the live container suites on your PR.

## Adding a New Test Case

- **Fast handler/unit test**: Use `mock.NewNetworkEntity()` + `session.New(entity)` for lock-free unit tests without opening sockets.
- **Standalone/cluster E2E test**: Reuse `tests/e2e/client` (`DialTCP`, `DialTCPTLS`, `DialWS`, `Request`, `Notify`, `WaitPush`, `WaitKick`, `SendRaw`) and `tests/e2e/app` roles (`standalone`, `master`, `gate`, `room`, `chat`) rather than creating ad-hoc binaries.
- **Chaos test**: Use `E2E_CHAOS_COMPOSE` to target the active compose file, inject faults (`docker compose kill` / `restart`), and assert both failover recovery and post-recovery zero leaks via `/stats`.
