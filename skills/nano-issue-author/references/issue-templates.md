# Nano Issue & Roadmap Templates

Copy and adapt the template matching your issue category.

## 1. Bug Report (`--label bug`)

```markdown
## Summary
One-sentence description of the defect and affected package (`cluster`, `session`, `scheduler`, etc.).

## Reproduction
1. Exact steps or minimal Go test snippet (strip unrelated application logic).
2. Command used (e.g. `go test -v -race -count=1 ./cluster -run TestFoo`).

## Expected Behavior
What should happen according to Nano's documented contract.

## Actual Behavior
Exact error messages, stack traces, `-race` report, or `/stats` leak numbers.

## Environment
- Nano version / commit: `v0.9.0` (or `git rev-parse --short HEAD`)
- Go version: `go1.26.0`
- OS / Arch: `linux/amd64` or `darwin/arm64`
- Topology: standalone | cluster (master + gates + backends)
```

## 2. Feature Request (`--label enhancement`)

```markdown
## Problem Statement
What limitation or real-world use case is hard or impossible today?

## Proposed Design & Go API
Concrete exported signatures, options, or protocol behavior:

```go
// Example proposed option or interface
```

## Scope Check (Core vs Ecosystem)
Why does this belong in `github.com/nano-ecosystem/nano` Core (minimal dependencies) rather than application code or `https://github.com/nano-ecosystem`?

## Backward Compatibility
Confirm wire protocol and existing exported API compatibility (or call out any subtle behavior changes).

## Alternatives Considered
Other approaches evaluated and why this design is preferred.

## Acceptance Criteria
- [ ] Implementation with Go doc comments
- [ ] Unit tests (`-race`) and/or E2E coverage
- [ ] Documentation updated
```

## 3. Milestone Tracking Issue (`--label enhancement --milestone vX.Y.Z`)

```markdown
## Overview
High-level objective and scope of Milestone `vX.Y.Z`.

## Design Principles
1. Principle 1
2. Principle 2

## Roadmap Checklist
- [ ] #<sub1> — <Sub-issue 1 title>
- [ ] #<sub2> — <Sub-issue 2 title>

## Release Gate
- [ ] All sub-issues completed and merged via CI-green PRs
- [ ] Documentation and website verified
- [ ] Maintainer sign-off before tagging `vX.Y.Z`
```

## 4. Sub-Issue (`--label enhancement --milestone vX.Y.Z`)

```markdown
Part of #<tracking-num>

### Objective
Clear statement of this single PR-sized deliverable.

### Deliverables
- Concrete file, package, or behavior item 1
- Concrete file, package, or behavior item 2

### Verification
- Expected tests, lint, E2E, or website checks required to close this issue
```
