# Contributor Workflow, CI & Releases

This guide describes how work flows from an issue or topic branch to a merged pull request and release in `github.com/nano-ecosystem/nano`.

## Branching & Worktree Discipline

- Never commit directly to `main`. Every change—including docs, CI, and release changelog updates—goes through a focused topic branch and Pull Request.
- Keep your primary checkout clean on `main` and use `git worktree` when working on isolated tasks or parallel changes:

  ```bash
  git worktree add /tmp/nano-<topic> -b <type>/<short-topic> main
  ```

- When merging via `gh pr merge --squash --delete-branch`, remove the local worktree first (`git worktree remove --force /tmp/nano-<topic>`) so git can cleanly delete the local branch ref.
- Keep each PR small and cohesive (one logical change, bug fix, or documentation unit per PR).

## Commit Messages & Authorship

- Use Conventional Commits with an imperative, single-line subject (`<= 70` characters):

  ```text
  <type>(<scope>): <concise imperative summary>
  ```

  Common types: `feat`, `fix`, `refactor`, `docs`, `test`, `perf`, `build`, `ci`, `chore`.
- All code comments, commit messages, PR descriptions, issues, and canonical documentation must be written in clear, idiomatic English (except the five localized directories `docs/{zh-CN,zh-TW,ja,ko,es}/`).
- Pull requests are merged using **Squash and Merge** to maintain a linear `main` history.

## Local Verification Matrix

Run the verification commands matching the files you modified before pushing:

| Touched Area | Required Local Commands |
| --- | --- |
| Any Go code | `gofmt -l .` (must be empty), `make vet`, `make lint`, `make build`, `make test` |
| `tests/e2e/**` | `make vet`, `make lint`, `make e2e-build` (+ relevant `make e2e-*` target if Docker is running) |
| `cluster/clusterpb/proto/*.proto` | `make proto`, then all Go checks above |
| `README.md`, `docs/**`, `website/**`, `skills/**`, `AGENTS.md` | `make website-test` (`cd website && bun install && bun run build && bun run test`) |
| Full pre-PR verification | `./tests/integration_test.sh` and `make website-test` |

> **Important**: `make test` runs `go test -v -race -count=1 ./...`. Always pass `-count=1` (see [Architecture & Invariants — Known Testing Pitfalls](architecture-invariants.md#6-known-testing-pitfalls)).

## GitHub Actions CI Matrix (12 Parallel Jobs)

Every PR targeting `main` runs 5 workflows in parallel (~1–2.5 minutes wall-clock):

| Workflow | Jobs | What It Verifies |
| --- | --- | --- |
| `.github/workflows/go.yml` | `Lint`, `Unit Tests (-race)`, `Build & Verify Examples/Tags`, `CLI Scaffold & Cross-Compile E2E` | `gofmt`, `go vet` (default + `e2e` tag), `golangci-lint` (default + `e2e` tag), `go test -race -count=1 ./...`, `go build ./...`, `benchmark` & `e2e` build tags, `nano` CLI scaffolding across all 3 templates + `add` generators + 6-target cross-compile |
| `.github/workflows/website.yml` | `Build & Test Website` | Astro 7 production build, Pagefind 6-locale indexing, `bun run test` (6-locale parity, zero broken links, built `dist/` integrity, AI/skills checks) |
| `.github/workflows/e2e-standalone.yml` | `E2E: Standalone TCP & TLS`, `E2E: Standalone Hybrid TCP+WS` | Docker Compose standalone transport, TLS, handshake, governance, middleware, and coalescing suites |
| `.github/workflows/e2e-cluster.yml` | `E2E: Cluster Minimal`, `E2E: Cluster Sharded (Multi-Gate)`, `E2E: Examples Cluster Smoke` | Docker Compose multi-node Coordinator/Gate/Backend clusters, Snowflake IDs, `Session.Call`, sharding, `HandleBatchPush`, and `examples/cluster` |
| `.github/workflows/e2e-resilience.yml` | `E2E: Cluster Chaos & Failover`, `E2E: Concurrency Stress & Zero Leaks` | Live `docker kill`/restart failover, Coordinator self-healing, Gate `SIGTERM` drain, 48-client churn, and `/stats` zero-leak assertions |

Wait for **all 12 checks** to turn green before merging (`gh pr checks <pr-number> --watch`).

## Issues, Milestones & Sub-Issues

- Multi-PR initiatives use a GitHub **Milestone** (`vX.Y.Z`), a **Tracking Issue** summarizing scope and release gates, and native GitHub **Sub-Issues** for each cohesive deliverable.
- Link every PR to its sub-issue with `Closes #<sub-issue>` and reference the tracking issue with `Part of #<tracking-issue>`.
- Update the Tracking Issue checklist immediately after merging each PR.

## Release Checklist

1. Confirm every Sub-Issue in the Milestone is merged and closed, and `main` is green across all 12 CI jobs.
2. Open a release preparation PR updating `CHANGELOG.md` (Keep a Changelog format), `nano.VERSION` in `interface.go` (when bumping library version), and any website release metadata.
3. Merge the release PR once all CI checks pass.
4. Create and push an annotated Git tag (`git tag -a vX.Y.Z -m "Release vX.Y.Z" && git push origin vX.Y.Z`), publish the GitHub Release (`gh release create vX.Y.Z`), close the Tracking Issue and Milestone, and deploy `website/` to [nanogg.dev](https://nanogg.dev) (`cd website && bun run build && bun run test && wrangler deploy`).
