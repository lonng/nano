# GitHub Copilot Instructions for Nano

Follow the canonical repository instructions in [AGENTS.md](../AGENTS.md) as the single source of truth.

## Quick Rules

- Keep `github.com/nano-ecosystem/nano` lean: external-dependency plugins (etcd/Consul/NATS/K8s discovery, KCP/QUIC transports, Prometheus/OTel exporters, client SDKs) belong in [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem).
- Write all code, Go doc comments, commit messages, PR descriptions, and canonical docs in idiomatic English.
- Never block the global single-goroutine `scheduler`; capture `mid := s.LastMid()` before spawning async work and reply via `scheduler.PushTask` + `s.ResponseMID(mid, resp)`.
- Load the matching skill in `skills/` before authoring PRs (`skills/nano-pr-author/SKILL.md`), Issues (`skills/nano-issue-author/SKILL.md`), E2E tests (`skills/nano-e2e-testing/SKILL.md`), or 6-language docs (`skills/nano-docs-sync/SKILL.md`).
- Run `gofmt -l .`, `make vet`, `make lint`, `make build`, `make test` (always with `-count=1`), and `make website-test` (for docs/website/skills changes) before opening a PR.
