# 6-Locale Documentation & Website Checklist

## Canonical 9 User Guides

Each of these 9 files must exist in `docs/` (English) and in all 5 localized directories (`docs/zh-CN/`, `docs/zh-TW/`, `docs/ja/`, `docs/ko/`, `docs/es/`), plus `README.md` at repo root and in each locale directory:

| File | `group` | `order` |
| --- | --- | --- |
| `get_started.md` | `start` | `10` |
| `cli.md` | `start` | `15` |
| `design_patterns.md` | `start` | `20` |
| `communication_protocol.md` | `protocol` | `10` |
| `route_compression.md` | `protocol` | `20` |
| `clustering.md` | `production` | `10` |
| `transports_and_security.md` | `production` | `20` |
| `observability_and_operations.md` | `production` | `30` |
| `configuration_reference.md` | `reference` | `10` |

## Relative Link Rules

- Inside root `README.md`, links to guides use `./docs/<guide>.md` and assets use `media/<file>.svg`.
- Inside `docs/<guide>.md`, links to sibling guides use `./<guide>.md` and images use `./images/<file>.svg`.
- Inside `docs/<locale>/README.md`, links to localized guides use `./<guide>.md`, English root uses `../../README.md`, and `media/` uses `../../media/<file>.svg`.
- Inside `docs/<locale>/<guide>.md`, links to images use `../images/<file>.svg`.
- Never use absolute `github.com/nano-ecosystem/nano/blob/main/...` links for intra-doc links when a relative path works (relative links are rewritten cleanly by the Astro site and checked by `bun run test`).

## Pre-PR Docs Checklist

- [ ] Updated English canonical doc (`README.md` or `docs/<guide>.md`) with verified Go API names.
- [ ] Updated all 5 native localized mirrors (`zh-CN`, `zh-TW`, `ja`, `ko`, `es`) with matching `group` and `order`.
- [ ] Referenced [`https://github.com/nano-ecosystem`](https://github.com/nano-ecosystem) for third-party plugins and client SDKs where relevant.
- [ ] Added/updated paired light & dark SVGs if changing diagrams.
- [ ] Passed `make website-test` (`bun run build && bun run test`) with 0 failures and 0 broken links.
