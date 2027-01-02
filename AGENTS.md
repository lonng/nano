# Working on Nano (`github.com/nano-ecosystem/nano`)

Nano is a lightweight, high-performance game server networking framework for Go (Go 1.26+).
It combines a compact binary wire protocol (`internal/packet`, `internal/framing`, `internal/message`), TCP/TLS/WebSocket/Hybrid transports, multi-lane lock-free logic scheduling (`scheduler`), component-based handler dispatch (`component`), session groups (`Group`), and built-in gRPC clustering (`cluster`).

## Scope: Core vs Ecosystem

Keep `github.com/nano-ecosystem/nano` lean with minimal `go.mod` dependencies (standard library, `grpc`, `protobuf`, `gorilla/websocket`, `bwmarrin/snowflake`, `google/uuid`, plus `spf13/cobra` scoped to `cmd/nano` / `internal/cli` — zero `urfave/cli`):

- **Core (`github.com/nano-ecosystem/nano`)**: Wire protocol (`internal/packet`, `internal/framing`, `internal/message`), built-in transports and `cluster.Transport` interface, restartable global `scheduler` + `Lane`, `KeyedQueue[K]`, `Actor[K, S]`, and `Async`/`Result[T]`, session/group lifecycle (`session.Connections`, `s.Context()`, `s.SyncIfDirty()`), component reflection & `SessionCloser`, Unified Node Architecture (`Unified` / `Seed` / `Edge` / `Domain`) + gRPC clustering, `cluster.Discovery` / `cluster.Metrics` interfaces, `codec` (`codec.Protobuf()`, `codec.JSON()`), `nanotest`, Cobra-powered `nano` CLI (`cmd/nano`, `internal/cli`), examples, benchmarks/fuzzers, E2E tests, docs, website, and Agent Skills.
- **Ecosystem ([`github.com/nano-ecosystem`](https://github.com/nano-ecosystem))**: Official client SDKs (`nano-client-go`, `nano-client-ts`, `nano-client-python`, `nano-client-csharp`, `nano-client-rust`) and external-dependency plugins (etcd/Consul/NATS/Kubernetes `cluster.Discovery` backends, KCP/QUIC `cluster.Transport` adapters, Prometheus/OpenTelemetry `cluster.Metrics` exporters, extra `codec.Codec` implementations). Do not add heavy external SDK dependencies to `nano-ecosystem/nano`.

## Agent Skills Index (`skills/`)

Load the relevant skill before executing its workflow. Resolve each skill's bundled `references/` relative to its skill directory:

| Skill | Audience | When to load | Entry point |
| --- | --- | --- | --- |
| `nano-app-dev` | App developers | Building real-time servers, components, 3-arg handlers, lanes/actors/async I/O, groups, middlewares, or `nanotest` unit tests with Nano | [skills/nano-app-dev/SKILL.md](skills/nano-app-dev/SKILL.md) |
| `nano-cluster-architect` | App developers | Designing or deploying Unified/Seed/Edge/Domain topologies, Snowflake IDs, `Session.Sync`/`SyncIfDirty`/`Call`/`Notify`, sharding, `Discovery`, or probes | [skills/nano-cluster-architect/SKILL.md](skills/nano-cluster-architect/SKILL.md) |
| `nano-pr-author` | Repo contributors | Preparing branches/worktrees, commits, local checks, PR titles/descriptions, and CI/merge flow for `nano-ecosystem/nano` | [skills/nano-pr-author/SKILL.md](skills/nano-pr-author/SKILL.md) |
| `nano-issue-author` | Repo contributors | Searching duplicates, filing Bug Reports, Feature Requests, Milestone Tracking Issues, and native GitHub Sub-Issues | [skills/nano-issue-author/SKILL.md](skills/nano-issue-author/SKILL.md) |
| `nano-e2e-testing` | Repo contributors | Writing or debugging `-race` unit tests and `//go:build e2e` Docker Compose, chaos, and concurrency stress suites | [skills/nano-e2e-testing/SKILL.md](skills/nano-e2e-testing/SKILL.md) |
| `nano-docs-sync` | Repo contributors | Updating 6-language docs (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`), light/dark SVGs, `CHANGELOG.md`, and `website/` | [skills/nano-docs-sync/SKILL.md](skills/nano-docs-sync/SKILL.md) |

## Contributor Engineering References (`docs/dev/`)

Read only the reference page relevant to the area you are editing. Do not load the entire reference tree wholesale; `CLAUDE.md` imports only this file.

| Area | Reference |
| --- | --- |
| Package ownership, examples, website, and Core vs Ecosystem boundary | [docs/dev/repository-map.md](docs/dev/repository-map.md) |
| Scheduler lanes, `Async`/`Result[T]`, immutable `ctx` MID (`s.Respond`), cluster lifecycle, wire compatibility, and test pitfalls | [docs/dev/architecture-invariants.md](docs/dev/architecture-invariants.md) |
| Worktrees, Conventional Commits, CI matrix and coverage gate, and release checklist | [docs/dev/workflow.md](docs/dev/workflow.md) |
| Containerized multi-topology E2E, chaos, and stress harness | [tests/e2e/README.md](tests/e2e/README.md) |
| Public contribution policy and coding conventions | [CONTRIBUTING.md](CONTRIBUTING.md) |

## Non-Negotiable Engineering Invariants

- **Never block the global scheduler goroutine.** Pick an appropriate component execution mode (`component.WithDedicatedScheduler()`, `WithUIDScheduler()`, `WithSessionScheduler()`, `WithKeyedScheduler(...)`, or `WithConcurrent()`) or offload slow I/O with `scheduler.Async(ctx, fn)` (`*scheduler.Result[T]` via `.Then(...)` or `.Await(ctx)`), `scheduler.KeyedQueue[K]`, or `scheduler.Actor[K, S]`. Root `nano` intentionally has no redundant async/call wrappers (`nano.Async`/`nano.Call`/`nano.CallAsync` do not exist): use `s.Call(ctx, route, req, &resp)` on the session and `scheduler.Async` in `scheduler`.
- **Canonical 3-arg handlers, immutable `ctx` MID, and wire compatibility.** Valid component handlers match `func(*Comp) M(ctx context.Context, s *session.Session, req *T | []byte) (*Resp | []byte, error)` or `error`. `LastMID`, `Response`, and `ResponseMID` are removed; return `(*Resp, error)` directly or reply explicitly via `s.Respond(ctx, v)` using the immutable MID in `ctx`. `pipeline.HandlerFunc` is `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`. Never break `internal/packet` 4-byte framing, `internal/framing`, or `internal/message` encoding without an explicit versioned migration.
- **Normalized options & package layout.** Use `codec` (`codec.JSON()`, `codec.Protobuf()`), `nanotest` (`nanotest.NewSession()`, `nanotest.NewRequestContext(...)`), `session.Connections` (`service/` deleted), `nano.go` (was `interface.go`), `examples/customroute`, and normalized options (`WithCodec`, `WithRegistry`, `WithComponent`, `WithDebug()`, `WithWebSocket()`, `WithHybridTransport()`, `WithCheckOrigin`, `WithTLS`, `WithOnMemberRemoved`, `WithErrorHandler(func(ctx, s, route, err))`, `WithLogger(nano.Logger)`).
- **Zero leaked sessions or goroutines.** Implement `component.SessionCloser` (`OnSessionClosed`) when cleaning up component-owned state on dedicated/keyed lanes so cleanup runs on the component's own lane, honor `s.Context()` cancellation on close/kick, maintain `SessionClosed` propagation from Edge to visited Domain nodes, clean up `Group` memberships, and preserve `/stats` zero-leak convergence (`connections == 0`, `activeSessions == 0`, `schedulerQueueDepth == 0`).
- **Distinct Snowflake IDs & `Session.Sync()` / `SyncIfDirty()`.** Multi-edge topologies require distinct `WithNodeID` per Edge (`session.ResetNodeID`). Cluster dispatch automatically runs `s.SyncIfDirty()` after handlers complete; call `s.Sync()` explicitly if a Domain handler mutates `s.Bind`/`s.Set` and needs another service to observe it mid-handler before `s.Call`.
- **English-only canonical repo.** Write all code, comments, Go doc comments (starting with the exported symbol name), commit messages, issues, PRs, and canonical docs in idiomatic English. Localized mirrors live exclusively under `docs/{zh-CN,zh-TW,ja,ko,es}/`.
- **Proto sync.** After changing `cluster/clusterpb/proto/*.proto`, run `make proto` and commit generated Go/gRPC files in the same PR.
- **Testing & benchmark discipline.** `scheduler.Run()`/`Close()` is cleanly restartable across tests; still run `go test -v -race -count=1 ./...` (`make test`) to bypass the test cache and enforce zero flakes. Restore mutated `internal/env` globals in `t.Cleanup`. Use `make bench` for hot-path allocation checks and keep fuzz targets (`FuzzDecoderDecode`, `FuzzMessageDecode`, `FuzzParseManifest`) green. Keep every E2E Docker Compose host port strictly `< 32768`.

## Verification Commands

Run the checks matching the files you touched before pushing:

```bash
# Go changes
gofmt -l .                 # must produce no output
make vet                   # go vet ./... && go vet -tags e2e ./tests/e2e
make lint                  # golangci-lint (default + --build-tags e2e)
make build                 # go build -v ./...
make test                  # go test -v -race -count=1 ./...
make bench                 # go test -run=^$ -bench=. -benchmem ./...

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
- Wait for all applicable GitHub Actions checks plus the required 85% aggregate coverage gate (`Go` incl. `CLI Scaffold & Cross-Compile E2E` and `Windows CLI lifecycle (-race)`, `Website`, `E2E Unified`, `E2E Cluster`, `E2E Resilience`) to pass green before merging.
