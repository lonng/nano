# Nano Agent Skills

This directory contains reusable [Agent Skills](https://agentskills.io) for both **application developers** building real-time Go servers with `github.com/nano-ecosystem/nano` and **contributors** working on the Nano repository itself.

## Available Skills

### Application Development (Building *with* Nano)

| Skill | Description | Entry point |
| --- | --- | --- |
| `nano-app-dev` | Build, configure, and unit-test real-time game servers, chat services, and stateful TCP/WebSocket servers using `github.com/nano-ecosystem/nano` (`codec`, 4-tier schedulers, `scheduler.Async`/`Actor`, `nanotest`) | [nano-app-dev/SKILL.md](nano-app-dev/SKILL.md) |
| `nano-cluster-architect` | Design, configure, and deploy Nano's Unified Node Architecture (`Unified`, `Seed`, `Edge`, `Domain`, pluggable `cluster.Discovery`, `Session.Sync`/`Call`/`Notify`, auto dirty sync, sharding, health probes) | [nano-cluster-architect/SKILL.md](nano-cluster-architect/SKILL.md) |

### Repository Contribution (Working *on* `nano-ecosystem/nano`)

| Skill | Description | Entry point |
| --- | --- | --- |
| `nano-pr-author` | Prepare, verify, and open a compliant Pull Request to `github.com/nano-ecosystem/nano` (worktrees, Go style, verification loops, Conventional Commits, PR templates, CI checks) | [nano-pr-author/SKILL.md](nano-pr-author/SKILL.md) |
| `nano-issue-author` | Draft, classify, and create well-structured Bug Reports, Feature Requests, Milestone Tracking Issues, and native GitHub Sub-Issues | [nano-issue-author/SKILL.md](nano-issue-author/SKILL.md) |
| `nano-e2e-testing` | Write, run, and debug `-race` unit tests (`nanotest`), benchmarks (`make bench`), Go fuzz targets, and `//go:build e2e` Docker Compose, chaos failover, and concurrency stress tests | [nano-e2e-testing/SKILL.md](nano-e2e-testing/SKILL.md) |
| `nano-docs-sync` | Update, translate, validate, and deploy Nano's 6-language documentation (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`), SVGs, and Astro static site | [nano-docs-sync/SKILL.md](nano-docs-sync/SKILL.md) |

## Using These Skills

- **Install with the Skills CLI**:

  ```bash
  npx skills add nano-ecosystem/nano
  ```

- **Local repository checkouts**: AI coding agents working inside a `nano-ecosystem/nano` clone automatically discover the full index via [AGENTS.md](../AGENTS.md) (imported by [CLAUDE.md](../CLAUDE.md) and referenced by [.github/copilot-instructions.md](../.github/copilot-instructions.md)).
- **Remote / HTTP discovery**:
  - Agent instructions: `https://nanogg.dev/agents.md`
  - Machine-readable skill manifest: `https://nanogg.dev/skills.json`
  - LLM documentation index: `https://nanogg.dev/llms.txt`
  - Direct skill Markdown: `https://nanogg.dev/skills/<skill-name>.md`

## Third-Party Plugins & Ecosystem

Third-party integrations (`cluster.Discovery`, `cluster.Transport`, `cluster.Metrics` exporters) and official client SDKs live in [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem).
