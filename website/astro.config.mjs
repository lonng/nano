import { defineConfig } from 'astro/config';
import tailwindcss from '@tailwindcss/vite';
import { rehypeHeadingIds, unified } from '@astrojs/markdown-remark';
import { remarkStripTitle } from './src/lib/remark-strip-title.mjs';
import { remarkCallouts } from './src/lib/remark-callouts.mjs';
import { remarkDocLinks } from './src/lib/remark-doc-links.mjs';
import { rehypeHeadingAnchors } from './src/lib/rehype-heading-anchors.mjs';

const configuredBase = process.env.PUBLIC_SITE_BASE || '/';
const BASE = configuredBase === '/' ? '/' : `/${configuredBase.replace(/^\/+|\/+$/g, '')}/`;

export default defineConfig({
  site: 'https://nanogg.dev',
  base: BASE,
  output: 'static',
  trailingSlash: 'never',

  markdown: {
    processor: unified({
      remarkPlugins: [
        remarkStripTitle,
        remarkCallouts,
        [remarkDocLinks, { base: BASE, repo: 'https://github.com/nano-ecosystem/nano' }],
      ],
      rehypePlugins: [rehypeHeadingIds, rehypeHeadingAnchors],
    }),
    shikiConfig: {
      themes: {
        light: 'github-light',
        dark: 'github-dark-dimmed',
      },
      defaultColor: false,
    },
    defaultHighlightLang: 'sh',
  },

  vite: {
    plugins: [tailwindcss()],
    build: {
      cssTarget: ['chrome111', 'edge111', 'firefox114', 'safari16.4'],
    },
  },
});
