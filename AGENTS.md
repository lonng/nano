# Working on Nano (`github.com/nano-ecosystem/nano`)

Nano is a lightweight, high-performance game server networking framework for Go (Go 1.26+).
It combines a compact binary wire protocol (`internal/packet`, `internal/message`), TCP/TLS/WebSocket/Hybrid transports, single-goroutine logic scheduling (`scheduler`), component-based handler dispatch (`component`), session groups (`Group`), and built-in gRPC clustering (`cluster`).

## Scope: Core vs Ecosystem

Keep `github.com/nano-ecosystem/nano` lean with minimal `go.mod` dependencies (standard library, `grpc`, `protobuf`, `gorilla/websocket`, plus `spf13/cobra` scoped to `cmd/nano` / `internal/cli`):

- **Core (`github.com/nano-ecosystem/nano`)**: Wire protocol, built-in transports and `cluster.Transport` interface, scheduler (`LocalScheduler`, `KeyedQueue`), session/group lifecycle, component reflection, Unified Node Architecture (`Unified` / `Seed` / `Edge` / `Domain`) + gRPC clustering, `cluster.Discovery` / `cluster.Metrics` interfaces, protobuf/JSON serializers, Cobra-powered `nano` CLI (`cmd/nano`, `internal/cli`), examples, E2E tests, docs, website, and Agent Skills.
- **Ecosystem ([`github.com/nano-ecosystem`](https://github.com/nano-ecosystem))**: Third-party client SDKs (`nano-websocket-client`, `nano-egret-client`, etc.) and external-dependency plugins (etcd/Consul/NATS/Kubernetes `cluster.Discovery` backends, KCP/QUIC `cluster.Transport` adapters, Prometheus/OpenTelemetry `cluster.Metrics` exporters, extra serializers). Do not add heavy external SDK dependencies to `nano-ecosystem/nano`.

## Agent Skills Index (`skills/`)

Load the relevant skill before executing its workflow. Resolve each skill's bundled `references/` relative to its skill directory:

| Skill | Audience | When to load | Entry point |
| --- | --- | --- | --- |
| `nano-app-dev` | App developers | Building real-time servers, components, handlers, async I/O, groups, middlewares, or `mock` tests with Nano | [skills/nano-app-dev/SKILL.md](skills/nano-app-dev/SKILL.md) |
| `nano-cluster-architect` | App developers | Designing or deploying Unified/Seed/Edge/Domain topologies, Snowflake IDs, `Session.Sync`/`Call`/`RPC`, sharding, `Discovery`, or probes | [skills/nano-cluster-architect/SKILL.md](skills/nano-cluster-architect/SKILL.md) |
| `nano-pr-author` | Repo contributors | Preparing branches/worktrees, commits, local checks, PR titles/descriptions, and CI/merge flow for `nano-ecosystem/nano` | [skills/nano-pr-author/SKILL.md](skills/nano-pr-author/SKILL.md) |
| `nano-issue-author` | Repo contributors | Searching duplicates, filing Bug Reports, Feature Requests, Milestone Tracking Issues, and native GitHub Sub-Issues | [skills/nano-issue-author/SKILL.md](skills/nano-issue-author/SKILL.md) |
| `nano-e2e-testing` | Repo contributors | Writing or debugging `-race` unit tests and `//go:build e2e` Docker Compose, chaos, and concurrency stress suites | [skills/nano-e2e-testing/SKILL.md](skills/nano-e2e-testing/SKILL.md) |
| `nano-docs-sync` | Repo contributors | Updating 6-language docs (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`), light/dark SVGs, `CHANGELOG.md`, and `website/` | [skills/nano-docs-sync/SKILL.md](skills/nano-docs-sync/SKILL.md) |

## Contributor Engineering References (`docs/dev/`)

Read only the reference page relevant to the area you are editing. Do not load the entire reference tree wholesale; `CLAUDE.md` imports only this file.

| Area | Reference |
| --- | --- |
| Package ownership, examples, website, and Core vs Ecosystem boundary | [docs/dev/repository-map.md](docs/dev/repository-map.md) |
| Scheduler, async `LastMid`/`ResponseMID`, cluster lifecycle, wire compatibility, and test pitfalls | [docs/dev/architecture-invariants.md](docs/dev/architecture-invariants.md) |
| Worktrees, Conventional Commits, 12-job CI matrix, and release checklist | [docs/dev/workflow.md](docs/dev/workflow.md) |
| Containerized multi-topology E2E, chaos, and stress harness | [tests/e2e/README.md](tests/e2e/README.md) |
| Public contribution policy and coding conventions | [CONTRIBUTING.md](CONTRIBUTING.md) |

## Non-Negotiable Engineering Invariants

- **Never block the global scheduler goroutine.** Offload slow I/O to worker goroutines or `scheduler.KeyedQueue[K]`; capture `mid := s.LastMid()` synchronously before leaving the handler and reply via `scheduler.PushTask` + `s.ResponseMID(mid, resp)`.
- **Preserve handler & wire compatibility.** Valid component handlers match `(*session.Session, *T) error` or `(*session.Session, []byte) error`. Never break `internal/packet` 4-byte framing, `internal/message` encoding, or public Go option signatures without an explicit versioned migration.
- **Zero leaked sessions or goroutines.** Maintain `SessionClosed` propagation from Edge to visited Domain nodes, clean up `Group` memberships in `session.Lifetime.OnClosed`, and preserve `/stats` zero-leak convergence (`connections == 0`, `activeSessions == 0`, `schedulerQueueDepth == 0`).
- **Distinct Snowflake IDs & `Session.Sync()`.** Multi-edge topologies require distinct `WithNodeID` per Edge; Domain nodes mutating `s.Bind` or `s.Set` must call `s.Sync()`.
- **English-only canonical repo.** Write all code, comments, Go doc comments (starting with the exported symbol name), commit messages, issues, PRs, and canonical docs in idiomatic English. Localized mirrors live exclusively under `docs/{zh-CN,zh-TW,ja,ko,es}/`.
- **Proto sync.** After changing `cluster/clusterpb/proto/*.proto`, run `make proto` and commit generated Go/gRPC files in the same PR.
- **Known test constraints.** Always pass `-count=1` to `go test ./...` (`TestNodeStartup` closes the package-level one-shot scheduler). Restore mutated `internal/env` globals in `t.Cleanup`. Keep every E2E Docker Compose host port strictly `< 32768`.

## Verification Commands

Run the checks matching the files you touched before pushing:

```bash
# Go changes
gofmt -l .                 # must produce no output
make vet                   # go vet ./... && go vet -tags e2e ./tests/e2e
make lint                  # golangci-lint (default + --build-tags e2e)
make build                 # go build -v ./...
make test                  # go test -v -race -count=1 ./...

# E2E harness changes
make e2e-build             # compiles //go:build e2e without Docker
# + matching make e2e-* target when Docker is available

# Docs, README, website, skills, or AGENTS.md changes
make website-test          # builds Astro + Pagefind and runs bun run test
```

## Delivery

- Every change goes through a focused topic branch (or `git worktree`) and Pull Request against `main` — never push directly to `main`.
- Use Conventional Commits (`<type>(<scope>): <imperative summary>`, `<= 70` chars) for commit messages and PR titles; PRs merge via **Squash and Merge**.
- Follow [skills/nano-pr-author/SKILL.md](skills/nano-pr-author/SKILL.md) for PRs and [skills/nano-issue-author/SKILL.md](skills/nano-issue-author/SKILL.md) for Issues.
- Wait for all 12 GitHub Actions checks (`Go` incl. `CLI Scaffold & Cross-Compile E2E`, `Website`, `E2E Unified`, `E2E Cluster`, `E2E Resilience`) to pass green before merging.
