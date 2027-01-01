---
name: nano-issue-author
description: 'Draft, classify, and create well-structured GitHub Issues, Bug Reports, Feature Requests, Milestone Tracking Issues, and native GitHub Sub-Issues for github.com/nano-ecosystem/nano. Use when filing bugs, proposing new Nano APIs or features, planning a milestone roadmap, or triaging duplicate issues.'
---

# Authoring GitHub Issues for Nano (`github.com/nano-ecosystem/nano`)

Follow this workflow whenever filing an issue, feature proposal, or roadmap in `github.com/nano-ecosystem/nano`.

Resolve `references/` paths relative to this skill directory:
- [Issue & Roadmap Templates](references/issue-templates.md)

## 1. Search Before Filing

Always check existing open and closed issues and PRs first to avoid duplicates:

```bash
gh issue list --repo nano-ecosystem/nano --state all --search "<keywords>" --limit 20
gh pr list --repo nano-ecosystem/nano --state all --search "<keywords>" --limit 10
```

If an existing issue already covers the problem, add your reproduction details or use case as a comment instead of opening a duplicate.

## 2. Choose the Right Issue Type & Repository

| Request Type | Target Repo | Label | Required Sections |
| --- | --- | --- | --- |
| Reproducible defect, race condition, memory/session leak, or doc inaccuracy | `nano-ecosystem/nano` | `bug` | Minimal repro, expected vs actual, logs/`-race`/stack trace, Nano commit + Go version + OS |
| Core framework capability, API enhancement, performance, or testing improvement | `nano-ecosystem/nano` | `enhancement` | Problem statement, concrete Go API/behavior proposal, alternatives, backward-compatibility impact |
| Third-party plugin (etcd/Consul/K8s discovery, KCP/QUIC transport, Prometheus/OTel exporter, client SDK) | [`nano-ecosystem`](https://github.com/nano-ecosystem) | `enhancement` | Integration scope, target Nano extension interface (`cluster.Discovery`, `cluster.Transport`, `cluster.Metrics`, `serialize.Serializer`) |
| Usage or architecture question | `nano-ecosystem/nano` | `question` | What you are building, docs/examples already checked, concrete blocker |
| Multi-PR milestone roadmap | `nano-ecosystem/nano` | `enhancement` + Milestone | Tracking Issue (`vX.Y.Z Tracking: ...`) + native linked Sub-Issues |

## 3. Core Quality Rules

1. **Idiomatic English only**: Write every issue title, description, code snippet, and checklist in clear, concise English.
2. **Evidence over speculation**:
   - Bug reports must include a **minimal self-contained repro** or failing test, exact error output or `-race` trace, and the Nano version/commit + `go version`.
   - Feature requests must state **why** the capability belongs in `nano-ecosystem/nano` Core (rather than application code or `nano-ecosystem`), propose **concrete Go signatures**, and explicitly state **backward-compatibility impact**.
3. **Actionable titles**: Use clear, scannable titles (`<area>: <concise problem or proposal>`), for example:
   - `cluster: domain sessions leak when edge disconnects during RPC`
   - `session: support context-aware synchronous Session.Call`
   - `v0.10.0 Tracking: AI-Native & Agent-Ready Repository Architecture`
4. **Keep roadmaps self-contained**: Frame milestone roadmaps as Nano's own engineering plan with measurable acceptance criteria and release checklists.

## 4. Creating Issues & Native Sub-Issues via `gh`

### Single Issue
```bash
gh issue create --repo nano-ecosystem/nano \
  --title "<area>: <concise summary>" \
  --label "bug" \
  --body-file /tmp/issue.md
```

### Milestone Tracking Issue + Native Linked Sub-Issues
1. Create the Milestone (if not yet created):
   ```bash
   gh api repos/nano-ecosystem/nano/milestones -X POST -f title="vX.Y.Z" -f description="<milestone summary>"
   ```
2. Create the Tracking Issue assigned to `--milestone "vX.Y.Z"`.
3. Create each cohesive Sub-Issue with `Part of #<tracking-num>`, assigned to the same Milestone, then link it natively:
   ```bash
   SUB_ID=$(gh api repos/nano-ecosystem/nano/issues/<sub-num> --jq '.id')
   gh api repos/nano-ecosystem/nano/issues/<tracking-num>/sub_issues -X POST -F sub_issue_id="$SUB_ID"
   ```
4. Keep the Tracking Issue's markdown checklist (`- [ ] #<sub-num> — <title>`) updated live as each PR merges.

See [references/issue-templates.md](references/issue-templates.md) for copy-pasteable templates for all four issue categories.
