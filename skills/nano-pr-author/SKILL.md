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

- **Belongs in `nano-ecosystem/nano` Core**: Wire protocol, transports (TCP/TLS/WS/Hybrid/`cluster.Transport` interface), scheduler, session/group lifecycle, component reflection, Unified Node Architecture (`Unified`, `Seed`, `Edge`, `Domain`) + gRPC clustering (`clusterpb` `service Seed`, `edgeAddr`), `cluster.Discovery`/`cluster.Metrics` interfaces, protobuf/JSON serializers, Cobra-powered `nano` CLI (`cmd/nano`, `internal/cli`), examples, E2E tests, docs, website, and Agent Skills.
- **Belongs in [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem)**: External-dependency plugins (etcd, Consul, NATS, Kubernetes discovery; KCP/QUIC transports; Prometheus/OpenTelemetry exporters; Redis/database adapters; client SDKs). Do **not** add heavy external SDK dependencies to `nano-ecosystem/nano`'s `go.mod`.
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
- **Backward compatibility**: Do not break released wire framing (`internal/packet`, `internal/message`) or public Go signatures without an explicit versioned migration. Keep `cmd/nano` and `internal/cli` lightweight (built on `spf13/cobra` without pulling heavy runtime dependencies).
- **Concurrency & zero leaks**: Never block the global scheduler goroutine; restore any mutated `internal/env` globals in `t.Cleanup(...)` inside tests; ensure goroutines and session maps drain cleanly on disconnect/shutdown.
- **Tests for every behavior change**: Add unit tests (including `-race` coverage for concurrent code) for every bug fix or feature.

## 4. Mandatory Local Verification

Run the exact commands for the files you modified before pushing:

```bash
# Always for Go changes:
gofmt -l .                     # must output nothing
make vet                       # go vet ./... && go vet -tags e2e ./tests/e2e
make lint                      # golangci-lint (default + e2e build tag)
make build                     # go build -v ./...
make test                      # go test -v -race -count=1 ./... (ALWAYS -count=1!)

# When touching tests/e2e/:
make e2e-build                 # verifies //go:build e2e compilation
# + run the matching make e2e-* target when Docker is available

# When touching README.md, docs/, website/, skills/, or AGENTS.md:
make website-test              # builds Astro + Pagefind and runs bun run test
```

> **Pitfall**: Always pass `-count=1` to `go test ./...` because `cluster/node_test.go` (`TestNodeStartup`) closes Nano's package-level one-shot scheduler channel.

## 5. Commit Message & PR Title Format

Use **Conventional Commits** with an imperative, single-line subject (`<= 70` characters):

```text
<type>(<scope>): <concise imperative summary>
```

Allowed types: `feat`, `fix`, `refactor`, `docs`, `test`, `perf`, `build`, `ci`, `chore`.

Examples:
- `fix(cluster): drain mirrored domain sessions on edge disconnect`
- `feat(session): add synchronous request-response Session.Call RPC`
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
- Exact local commands executed and their outcomes (e.g. `make vet`, `make lint`, `make test`, `make website-test`)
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
2. Watch all 12 parallel GitHub Actions checks (`Go` incl. `CLI Scaffold & Cross-Compile E2E`, `Website`, `E2E Unified`, `E2E Cluster`, `E2E Resilience`) until every check is green:

   ```bash
   gh pr checks <pr-number> --watch
   ```

3. Fix any CI failure before merging; never bypass failing checks.
4. When using a local worktree, remove it (`git worktree remove --force /tmp/nano-<topic>`) before running `gh pr merge <pr-number> --squash --delete-branch`.
5. If the PR belongs to a Milestone Tracking Issue, check off its item on the Tracking Issue right after merge.
