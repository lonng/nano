---
name: nano-pr-author
description: 'Prepare, verify, and open a compliant Pull Request to github.com/nano-ecosystem/nano. Use whenever contributing code, bug fixes, features, tests, docs, or CI changes to the Nano repository, or when asked to write a PR title, PR description, commit message, or pre-PR verification checklist for Nano.'
---

# Authoring Pull Requests for Nano (`github.com/nano-ecosystem/nano`)

Follow this end-to-end workflow before opening any pull request against `nano-ecosystem/nano`.

Resolve `references/` paths relative to this skill directory:
- [Detailed PR Review & Verification Checklist](references/pr-checklist.md)

When working inside a `nano-ecosystem/nano` checkout, also consult `AGENTS.md`, `CONTRIBUTING.md`, and the relevant page under `docs/dev/`.

## 1. Scope & Architecture Check

Before writing code, verify the change belongs in **`nano-ecosystem/nano` Core** rather than **`nano-ecosystem`**:

- **Belongs in `nano-ecosystem/nano` Core**: Wire protocol (`internal/packet`, `internal/message`, `internal/framing`), transports (TCP/TLS/WS/Hybrid/`cluster.Transport` interface), 4-tier component schedulers and `scheduler` primitives (`Lane`, `KeyedQueue`, `Actor`, `Async`/`Result`, restartable global scheduler), session/group lifecycle (`session.Connections`, `component.SessionCloser`, auto dirty `SyncIfDirty`), component reflection (3-arg context handlers), Unified Node Architecture (`Unified`, `Seed`, `Edge`, `Domain`) + gRPC clustering (`clusterpb` `service Seed`, `edgeAddr`), `cluster.Discovery`/`cluster.Metrics` interfaces, `codec` (`codec.Protobuf()`, `codec.JSON()`), `nanotest`, `spf13/cobra`-powered `nano` CLI (`cmd/nano`, `internal/cli`) and examples (`examples/cluster`, `examples/customroute`, `examples/demo`), benchmarks, fuzz tests, E2E tests, docs, website, and Agent Skills.
- **Belongs in [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem)**: External-dependency plugins (etcd, Consul, NATS, Kubernetes discovery; KCP/QUIC transports; Prometheus/OpenTelemetry exporters; Redis/database adapters; client SDKs). Do **not** add heavy external SDK or duplicate CLI framework dependencies to `nano-ecosystem/nano`'s `go.mod`.
- **One concern per PR**: Keep PRs small, focused, and independently reviewable. Do not mix unrelated refactors or formatting churn with a bug fix or feature.

## 2. Branch & Worktree Hygiene

- Never commit directly to `main`. Always branch from an up-to-date `main`:

  ```bash
  git worktree add /tmp/nano-<topic> -b <type>/<short-topic> main
  # or:
  git checkout -b <type>/<short-topic> main
  ```

- If you modify `cluster/clusterpb/proto/*.proto`, regenerate protobuf/gRPC files with `make proto` and commit the generated artifacts in the same PR.

## 3. Code & Documentation Standards

- **English only**: All code comments, package docs, identifiers, error strings, logs, commit messages, PR descriptions, and canonical English docs must be written in clear, idiomatic English. (Localized mirrors live strictly under `docs/{zh-CN,zh-TW,ja,ko,es}/`.)
- **Go doc comments**: Every exported type, function, method, constant, and variable must have a Go doc comment starting with the symbol's name.
- **Keep root `nano` clean**: Keep session RPC methods on `session.Session` (`s.Call`, `s.Notify`) and async/concurrency primitives in `scheduler` rather than adding duplicate top-level wrappers in `package nano`.
- **Wire & CLI hygiene**: Preserve wire framing (`internal/packet`, `internal/message`, `internal/framing`) and public Go signatures without an explicit versioned migration. Keep `cmd/nano`, `internal/cli`, and examples built exclusively on `spf13/cobra` without adding extra CLI frameworks or heavy runtime dependencies.
- **Concurrency & zero leaks**: Never block the global scheduler goroutine; use 4-tier component schedulers, `scheduler.Async`, and `component.SessionCloser` for race-free cleanup; restore any mutated `internal/env` globals in `t.Cleanup(...)` inside tests; ensure goroutines and session maps drain cleanly on disconnect/shutdown.
- **Tests for every behavior change**: Add unit tests using `nanotest` (including `-race` coverage for concurrent code) for every bug fix or feature, plus benchmarks or fuzz tests when touching hot paths or decoders.

## 4. Mandatory Local Verification

Run the exact commands for the files you modified before pushing:

```bash
# Always for Go changes:
gofmt -l .                     # must output nothing
make vet                       # go vet ./... && go vet -tags e2e ./tests/e2e
make lint                      # golangci-lint (default + e2e build tag)
make build                     # go build -v ./...
make test                      # go test -v -race -count=1 ./...

# When touching hot paths (framing, message, scheduler, group, cluster) or parsers:
make bench                     # go test -run=^$ -bench=. -benchmem ./...
go test -fuzz=FuzzDecoderDecode -fuzztime=10s ./internal/framing
go test -fuzz=FuzzMessageDecode -fuzztime=10s ./internal/message
go test -fuzz=FuzzParseManifest -fuzztime=10s ./internal/cli

# When touching tests/e2e/:
make e2e-build                 # verifies //go:build e2e compilation
# + run the matching make e2e-* target when Docker is available

# When touching README.md, docs/, website/, skills/, or AGENTS.md:
make website-test              # builds Astro + Pagefind and runs bun run test
```

> **Note**: Nano's global scheduler (`scheduler.Run()` / `scheduler.Close()`) is restartable, so repeated `-count=N` runs work cleanly for flake detection; `make test` uses `-count=1` to bypass Go's test cache.

## 5. Commit Message & PR Title Format

Use **Conventional Commits** with an imperative, single-line subject (`<= 70` characters):

```text
<type>(<scope>): <concise imperative summary>
```

Allowed types: `feat`, `fix`, `refactor`, `docs`, `test`, `perf`, `build`, `ci`, `chore`.

Examples:
- `fix(cluster): drain mirrored domain sessions on edge disconnect`
- `feat(scheduler): add typed Result.ThenMap continuation helper`
- `docs(clustering): document custom cluster.Discovery interface`
- `test(e2e): add domain kill failover chaos test`

Rules:
- Match the PR title to the same Conventional Commits format (PRs are merged via **Squash and Merge**).
- Do not include unrelated trailers or noisy auto-generated filler.

## 6. Writing the PR Description

Follow `.github/pull_request_template.md` completely and concisely:

```markdown
Closes #<issue-number>
Part of #<tracking-issue>   <!-- when part of a milestone tracking issue -->

### What problem does this PR solve?
Explain the bug, root cause, or feature gap in 2–4 sentences.

### What is changed and how does it work?
- Bullet list of key files and design decisions
- Explicitly state any Public API additions or backward-compatibility considerations

### Verification
- Exact local commands executed and their outcomes (e.g. `make vet`, `make lint`, `make test`, `make bench`, `make website-test`)
- Note any checks delegated to GitHub Actions (e.g. Docker E2E workflows when local Docker is unavailable)

### Checklist
- [x] Unit tests added or updated (with `-race` coverage where applicable)
- [x] `gofmt -l .` produces no output
- [x] `make vet` and `make lint` pass
- [x] `make test` (`go test -race -count=1 ./...`) passes
- [x] `make website-test` passes (when touching docs, website, skills, or AGENTS.md)
- [x] Documentation updated (if applicable)
```

## 7. CI & Merge Hygiene

1. Push the branch and open the PR with `gh pr create`.
2. Watch the required 85% aggregate coverage gate and all applicable GitHub Actions checks (`Go` incl. `CLI Scaffold & Cross-Compile E2E` and `Windows CLI lifecycle (-race)`, `Website`, `E2E Unified`, `E2E Cluster`, `E2E Resilience`) until every check is green:

   ```bash
   gh pr checks <pr-number> --watch
   ```

3. Fix any CI failure before merging; never bypass failing checks.
4. When using a local worktree, remove it (`git worktree remove --force /tmp/nano-<topic>`) before running `gh pr merge <pr-number> --squash --delete-branch`.
5. If the PR belongs to a Milestone Tracking Issue, check off its item on the Tracking Issue right after merge.
