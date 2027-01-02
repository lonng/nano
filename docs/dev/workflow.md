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

## GitHub Actions CI Matrix

Every PR targeting `main` runs 5 workflows in parallel (~1–2.5 minutes wall-clock):

| Workflow | Jobs | What It Verifies |
| --- | --- | --- |
| `.github/workflows/go.yml` | `Lint`, `Unit Tests (-race)`, `Build & Verify Examples/Tags`, `CLI Scaffold & Cross-Compile E2E`, `Windows CLI lifecycle (-race)` | `gofmt`, `go vet` (default + `e2e` tag), `golangci-lint` (default + `e2e` tag), `go test -race -count=1 ./...`, `go build ./...`, `benchmark` & `e2e` build tags, `nano` CLI scaffolding across all 3 templates + `add` generators + 6-target cross-compile, CLI exit codes and streams, native Windows process cleanup and certificate restrictions |
| `.github/workflows/website.yml` | `Build & Test Website` | Astro 7 production build, Pagefind 6-locale indexing, `bun run test` (6-locale parity, zero broken links, built `dist/` integrity, AI/skills checks) |
| `.github/workflows/e2e-unified.yml` | `E2E (unified-tcp-tls)`, `E2E (unified-hybrid)` | Docker Compose Unified node transport, TLS, handshake, governance, middleware, and coalescing suites |
| `.github/workflows/e2e-cluster.yml` | `E2E (cluster-minimal)`, `E2E (cluster-sharded)`, `E2E (examples-cluster)` | Docker Compose multi-node Seed/Edge/Domain clusters, Snowflake IDs, `Session.Call`, sharding, `HandleBatchPush`, and `examples/cluster` |
| `.github/workflows/e2e-resilience.yml` | `E2E (cluster-chaos)`, `E2E (concurrency-stress)` | Live `docker kill`/restart failover, Seed self-healing, Edge `SIGTERM` drain, 48-client churn, and `/stats` zero-leak assertions |

Wait for **all applicable checks plus the aggregate gate** to turn green before merging (`gh pr checks <pr-number> --watch`).

## Required aggregate coverage

The **Aggregate coverage (85%)** check applies to the entire Go module, not to
changed lines or the average of package percentages. The Go workflow calls
the three reusable E2E workflows so all artifacts belong to the same run
and revision. A failed, cancelled or skipped producer, a missing profile
or conflicting block metadata fails the gate. Do not override a red gate.

The Windows CLI job must also pass. It tests platform-specific process
shutdown and rejection of local certificate issuance on a native runner.
Its results do not enter the Linux coverage profile: the platforms compile
different source files, so their statement inventories differ.

1. The race-enabled unit run instruments all module packages, including
   examples, generated code and the explicit benchmark fixture that Go
   normally skips under `testdata`. This provides the inventory, including
   zero-hit blocks. Code with no executable statements is not 100% covered.
2. The CLI and native chaos jobs collect counters from the binaries they
   launch. Each of the seven Compose jobs records both the Go test client's
   hits and server hits via `GOCOVERDIR`. The override and instrumented
   builds are CI-only. A hard kill cannot flush counters: the chaos suite
   restarts its victim, and every service must subsequently write counters
   on graceful shutdown. Never target a shared cluster.
3. [The gate](../../.github/coverage/gate.py) identifies a block by file and
   source coordinates and counts its statements once if **any** run hit
   it. It checks `100 * covered >= 85 * total` before display rounding.
   For example, 8,499/10,000 fails even if a one-decimal badge says 85.0%.
   The main-branch badge uses the same aggregate result.

To diagnose a PR, open its **Go** run. Download the aggregate artifact to
a fresh directory and inspect package totals and missed functions from
the **same checkout** used by that run:

```sh
run=123456789  # replace with the Go workflow run ID
out=$(mktemp -d)
gh run download "$run" -n go-coverage-profile -D "$out"
cat "$out/coverage.md"
go tool cover -func="$out/coverage.out"
go tool cover -html="$out/coverage.out" -o "$out/coverage.html"
```

For an independent recomputation, download all `profile-*` artifacts of
that run and copy their `.out` files into one fresh directory. From the
repository root, run `python3 .github/coverage/gate.py /path/to/profiles`.
It writes `coverage.md` and `coverage.out` in the current directory and
returns nonzero below the floor. For a missing report, inspect the failing
producer and the server shutdown logs before rerunning; do not substitute
an older artifact. Run the gate tests with
`python3 -B -m unittest discover -s .github/coverage`. The local
`make test` target alone is not a reproduction of aggregate coverage.

## Issues, Milestones & Sub-Issues

- Multi-PR initiatives use a GitHub **Milestone** (`vX.Y.Z`), a **Tracking Issue** summarizing scope and release gates, and native GitHub **Sub-Issues** for each cohesive deliverable.
- Link every PR to its sub-issue with `Closes #<sub-issue>` and reference the tracking issue with `Part of #<tracking-issue>`.
- Update the Tracking Issue checklist immediately after merging each PR.

## Release Checklist

1. Confirm every Sub-Issue in the Milestone is merged and closed, and `main` is green including the aggregate coverage gate.
2. Open a release preparation PR updating `CHANGELOG.md` (Keep a Changelog format), `nano.Version` in `nano.go` (when bumping library version), and any website release metadata.
   Include the advisory identifiers of all publicly disclosed Nano runtime vulnerabilities fixed in the release, affected versions, and upgrade instructions. Coordinate disclosure first; never paste a private report into the changelog.
3. Merge the release PR once all CI checks pass.
4. Check that the release commit has passed CI on `main` and that immutable releases are enabled. Create and push an **annotated** tag at that commit (`git tag -a vX.Y.Z -m "Release vX.Y.Z" && git push origin vX.Y.Z`). Do **not** publish a release manually.
5. Watch [Release](../../.github/workflows/release.yml). The build job has no write permission. The next job signs the six CLI archives and checksum list using GitHub artifact attestations (SLSA build provenance). Only the final job can publish; it verifies each subject against the repository, workflow, tag and source commit, checks the manifest, and creates the release with all eight assets. Verify a download using the [CLI instructions](../cli.md#prebuilt-binaries).
6. If signing or verification fails, investigate the run before retrying. Check for an unpublished draft if an upload failed. Do not use `--clobber`, move the tag, or replace a published artifact. Use a new patch version to correct a published release. Releases before this workflow are not retroactively attested.
7. Confirm publication, close the Tracking Issue and Milestone, and deploy `website/` to [nanogg.dev](https://nanogg.dev) (`cd website && bun run build && bun run test && wrangler deploy`).

Every PR rehearses the same cross-platform packaging and SHA-256 checks in the CLI job, without a tag, signing capability or release access. A rehearsal is not evidence that a published artifact has been signed.
