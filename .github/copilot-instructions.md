# GitHub Copilot Instructions for Nano

Follow the canonical repository instructions in [AGENTS.md](../AGENTS.md) as the single source of truth.

## Quick Rules

- Keep `github.com/nano-ecosystem/nano` lean (zero `urfave/cli`, Cobra scoped to `cmd/nano` / `internal/cli`): external-dependency plugins (etcd/Consul/NATS/K8s discovery, KCP/QUIC transports, Prometheus/OTel exporters, extra `codec.Codec` adapters, client SDKs) belong in [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem).
- Write all code, Go doc comments, commit messages, PR descriptions, and canonical docs in idiomatic English.
- Never block the global single-goroutine `scheduler`: select a component execution lane (`component.WithDedicatedScheduler()`, `WithUIDScheduler()`, `WithSessionScheduler()`, `WithKeyedScheduler(...)`, `WithConcurrent()`) or offload slow I/O with `scheduler.Async(ctx, fn)` (`*scheduler.Result[T]` `.Then`/`.Await`), `scheduler.KeyedQueue[K]`, or `scheduler.Actor[K, S]`. Root `nano` has no redundant `Async`/`Call`/`CallAsync` wrappers—use `s.Call(ctx, route, req, &resp)` and `scheduler.Async`.
- Use canonical 3-arg handlers (`func(*Comp) M(ctx context.Context, s *session.Session, req *T | []byte) (*Resp | []byte, error)` or `error`), immutable request MIDs in `ctx` (`s.Respond(ctx, v)` — `LastMID`/`Response`/`ResponseMID` were removed), `pipeline.HandlerFunc(ctx, s, msg)`, `codec` (`codec.JSON()`, `codec.Protobuf()`), `nanotest`, `session.Connections` (`service/` removed), `component.SessionCloser`, and normalized `nano.With*` options (`WithCodec`, `WithRegistry`, `WithComponent`, `WithDebug()`, `WithWebSocket()`, `WithHybridTransport()`, `WithCheckOrigin`, `WithTLS`, `WithOnMemberRemoved`, `WithErrorHandler(func(ctx, s, route, err))`, `WithLogger(nano.Logger)`).
- Load the matching skill in `skills/` before authoring PRs (`skills/nano-pr-author/SKILL.md`), Issues (`skills/nano-issue-author/SKILL.md`), E2E tests (`skills/nano-e2e-testing/SKILL.md`), or 6-language docs (`skills/nano-docs-sync/SKILL.md`).
- Run `gofmt -l .`, `make vet`, `make lint`, `make build`, `make test` (`-race -count=1`), `make bench` (when touching hot paths), and `make website-test` (for docs/website/skills changes) before opening a PR.
