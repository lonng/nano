# Nano Pull Request Verification Checklist

Use this detailed checklist before requesting review or merging a PR in `github.com/nano-ecosystem/nano`.

## Code & API Quality

- [ ] Change is scoped to a single logical problem (bug fix, feature, refactor, docs, or test addition).
- [ ] No heavy third-party infrastructure SDKs or duplicate CLI frameworks added to `go.mod` (external adapters belong in [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem)).
- [ ] Every new exported symbol has an idiomatic English Go doc comment beginning with the symbol name.
- [ ] Root `nano` stays clean (session RPC on `session.Session`, async/concurrency primitives in `scheduler`).
- [ ] No blocking I/O added onto the global single-goroutine scheduler.
- [ ] Wire protocol framing (`internal/packet`, `internal/message`, `internal/framing`) and released exported signatures remain backward compatible.
- [ ] Any modified `internal/env` globals in tests are restored in `t.Cleanup(...)`.
- [ ] If `cluster/clusterpb/proto/*.proto` changed, `make proto` was run and generated Go/gRPC files are committed.

## Testing & Verification

- [ ] Bug fixes include a regression test that fails without the fix and passes with it.
- [ ] Concurrent code is verified with `go test -v -race -count=1 ./...` (using `nanotest` for fast handler unit tests).
- [ ] When modifying hot paths or parsers (`internal/framing`, `internal/message`, `internal/cli`, `scheduler`, `group`, `cluster`), `make bench` and the relevant Go fuzz targets pass cleanly.
- [ ] `gofmt -l .` produces zero output.
- [ ] `make vet` passes (`./...` and `-tags e2e ./tests/e2e`).
- [ ] `make lint` passes (`./...` and `--build-tags e2e ./tests/e2e`).
- [ ] `make build` and `make e2e-build` succeed.
- [ ] If `README.md`, `docs/`, `website/`, `skills/`, or `AGENTS.md` changed, `make website-test` passes with zero broken links and 6-locale parity.
- [ ] Any new E2E Docker Compose host port stays strictly below `32768`.

## PR Metadata & History

- [ ] PR title follows Conventional Commits (`<type>(<scope>): <imperative summary>`, `<= 70` chars).
- [ ] PR body fills all sections of `.github/pull_request_template.md` and includes concrete verification evidence.
- [ ] Related issues are linked with `Closes #<num>` / `Fixes #<num>` and `Part of #<tracking>` where applicable.
- [ ] All 12 existing checks plus the 85% aggregate coverage gate pass before Squash and Merge.
