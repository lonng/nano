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

## Cloudflare Pages Deployment

- **Project name**: `nano-website`
- **Root directory**: `website`
- **Build command**: `bun install && bun run build`
- **Build output directory**: `dist`
- **Custom domain**: `nano.lonng.org`
