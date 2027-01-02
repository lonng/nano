# Nano Contributor Engineering References

This directory holds on-demand engineering references for human contributors and AI coding agents working **on `github.com/nano-ecosystem/nano` itself**.

User-facing guides live in the top-level [`docs/`](../get_started.md) directory (published to [nanogg.dev](https://nanogg.dev) in six languages). Files under `docs/dev/` are intentionally excluded from the user-facing documentation site so contributor internals stay separate from application guides.

Read only the reference page relevant to the area you are modifying:

| Reference | When to read |
| --- | --- |
| [Repository Map](repository-map.md) | Finding package ownership, internal modules, examples, E2E suites, website code, and the Core vs `nano-ecosystem` scope boundary |
| [Architecture & Invariants](architecture-invariants.md) | Modifying `scheduler`, `session`, `cluster`, `component`, `pipeline`, wire protocol (`internal/packet`, `internal/message`), transports, or tests |
| [Workflow, CI & Releases](workflow.md) | Branching with worktrees, running local verification, navigating the CI matrix and coverage gate, writing PRs/Issues, and preparing releases |
| [Security evidence](security-practices.md) | Reviewing OpenSSF criteria and distinguishing public evidence from maintainer declarations |
| [v0.13 architecture review](v0.13-design.md) | Proposed decisions only: inter-node mTLS, Seed HA, fault budgets and client transport profiles |

See also:

- [CONTRIBUTING.md](../../CONTRIBUTING.md) — Public contribution policy, coding style, and Conventional Commits format
- [tests/e2e/README.md](../../tests/e2e/README.md) — Containerized multi-topology E2E, chaos, and stress test guide
