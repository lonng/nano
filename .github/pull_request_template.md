<!--
Thank you for contributing to Nano!
Please read CONTRIBUTING.md before opening a pull request:
https://github.com/nano-ecosystem/nano/blob/main/CONTRIBUTING.md

AI coding agents: follow skills/nano-pr-author/SKILL.md and AGENTS.md.
-->

### What problem does this PR solve?
<!-- Link related issues (e.g., Closes #123, Part of #456) and summarize the problem or goal. -->

### What is changed and how does it work?
<!-- Explain the design, key changes, any public API additions, and backward-compatibility impact. -->

### Verification
<!-- List the exact commands executed locally (and any checks delegated to CI). -->

### Checklist
<!-- Check all items that apply. -->

- [ ] Unit tests added or updated (with `-race` coverage for concurrent code)
- [ ] `gofmt -l .` produces no output
- [ ] `make vet` and `make lint` pass
- [ ] `make test` (`go test -race -count=1 ./...`) passes
- [ ] `make website-test` passes (if touching `README.md`, `docs/`, `website/`, `skills/`, or `AGENTS.md`)
- [ ] Documentation updated (if applicable)
