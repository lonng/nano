# Nano Documentation Website

The official static documentation site for Nano, published at **[nano.lonng.org](https://nano.lonng.org)**.

Built with [Astro](https://astro.build) (static output), Tailwind CSS v4, Shiki syntax highlighting, and [Pagefind](https://pagefind.app) client-side search, powered by [Bun](https://bun.sh).

## Single Source of Truth

All documentation content lives directly in the repository's `../docs/` directory across all 6 languages (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `es`), and release history is parsed directly from `../CHANGELOG.md`. Diagrams are synced automatically from `../media/` and `../docs/images/`.

## Commands

```bash
bun install        # Install dependencies
bun run dev        # Start local dev server (http://localhost:4321)
bun run build      # Sync diagrams, build static dist/, and build Pagefind search index
bun run preview    # Preview the built dist/ locally
bun run test       # Verify 6-locale parity, repo markdown links, and zero broken links in dist/
```

## Cloudflare Deployment (`nano.lonng.org`)

Configured via [`wrangler.jsonc`](./wrangler.jsonc) using Cloudflare Workers Static Assets with custom domain `nano.lonng.org`:

```bash
bun install && bun run build
wrangler deploy
```

GitHub Actions (`.github/workflows/website.yml`) builds and verifies every PR and automatically deploys pushes to `main` when `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` repository secrets are configured (or via Cloudflare Workers Git integration targeting root directory `website` with build command `bun install && bun run build`).
