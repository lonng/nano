---
name: nano-docs-sync
description: 'Update, translate, validate, and deploy Nano documentation across all 6 languages (en, zh-CN, zh-TW, ja, ko, es), vector SVG diagrams, CHANGELOG.md, and the Astro + Pagefind static site (website/ -> https://nano.lonng.org). Use whenever modifying README.md, docs/, website/, or preparing documentation updates for a new Nano feature or release.'
---

# Maintaining Nano's 6-Language Documentation & Static Website

Nano publishes its documentation in **6 native languages** (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`) from a single source of truth (`README.md`, `docs/*.md`, `docs/{locale}/*.md`, `CHANGELOG.md`) consumed directly by the Astro 7 + Tailwind CSS v4 + Pagefind static website in `website/` (`https://nano.lonng.org`).

Resolve `references/` paths relative to this skill directory:
- [6-Locale Structure, Frontmatter & Deployment Checklist](references/locale-checklist.md)

## Non-Negotiable Documentation Rules

1. **Maintain 100% parity across all 6 locales.** Every change to `README.md` or any of the 8 canonical guides in `docs/*.md` must be reflected natively in:
   - `docs/zh-CN/` (Simplified Chinese)
   - `docs/zh-TW/` (Traditional Chinese)
   - `docs/ja/` (Japanese)
   - `docs/ko/` (Korean)
   - `docs/es/` (Spanish)
   Write natural, idiomatic prose in each language—never machine-literal translations or stale copies.
2. **Preserve frontmatter schema parity.** Every guide (`docs/*.md` and `docs/{locale}/*.md`) requires YAML frontmatter with:
   - `title`: localized page title
   - `description`: localized concise description
   - `group`: exact match to English (`start` | `protocol` | `production` | `reference`)
   - `order`: exact numeric match to English
3. **Never add extra top-level `.md` files to `docs/`.** `website/src/content.config.ts` loads `docs/*.md` (excluding `README.md`) as the 8 user guides, and `website/tests/site.test.ts` enforces exact file parity across all 6 locales. Contributor internals belong in `docs/dev/`.
4. **Keep light and dark vector SVGs paired.** Architecture and protocol diagrams live in `media/` and `docs/images/` as paired `*.svg` and `*-dark.svg` files.
5. **Never break relative markdown links or internal website links.** Verify every edit with `make website-test` (`bun run build && bun run test`).
6. **Keep `nano.lonng.org` AI endpoints in sync.** The website automatically builds `/llms.txt`, `/llms-full.txt`, `/agents.md`, `/skills.json`, and `/skills/<name>.md` from repository files—never hand-edit `website/dist/`.

## Verification Loop

Always run the website build and test suite after modifying `README.md`, `docs/`, `skills/`, `AGENTS.md`, or `website/`:

```bash
make website-test
# equivalent to:
cd website && bun install --frozen-lockfile && bun run build && bun run test
```

`bun run build` runs:
1. `bun scripts/sync-assets.mjs` (copies light/dark SVG assets into `website/public/`)
2. `astro build` (renders all 6 locale homes, 48 guide pages, 48 raw `.md` endpoints, `/releases`, `/llms.txt`, `/llms-full.txt`, `/agents.md`, `/skills.json`, `/skills/*.md`, `/sitemap.xml`)
3. `pagefind --site dist` (builds 6-language static WASM search indexes)

`bun run test` (`website/tests/site.test.ts`) verifies 6-locale parity, frontmatter alignment, zero broken relative markdown links, zero broken built HTML internal links, and AI/skills integrity.

## Deploying `https://nano.lonng.org`

Nano's website deploys via **Cloudflare Workers Static Assets** (`website/wrangler.jsonc`). Do **not** run `wrangler pages project create`. After merging to `main`, deploy with:

```bash
cd website && bun install --frozen-lockfile && bun run build && bun run test && wrangler deploy
```

Then verify `200 OK` on `https://nano.lonng.org/`, `/zh-CN/`, `/releases`, `/llms.txt`, `/agents.md`, and `/skills.json`.
