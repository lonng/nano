import { basename, dirname, relative, resolve, sep } from 'node:path';

// Rewrites GitHub-native relative links and SVG diagram embeds from `../docs/`
// into Astro routes and theme-aware dual light/dark SVGs for nanogg.dev.
const SITE_ROOT = resolve(process.cwd());
const REPO_ROOT = resolve(SITE_ROOT, '..');
const DOCS_ROOT = resolve(REPO_ROOT, 'docs');
const NON_EN = new Set(['zh-CN', 'zh-TW', 'ja', 'ko', 'es']);

function isExternal(url) {
  return /^[a-z][a-z\d+.-]*:/i.test(url) || url.startsWith('//');
}

function escapeAttr(str = '') {
  return str.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

export function remarkDocLinks({ base = '/', repo = 'https://github.com/nano-ecosystem/nano' } = {}) {
  const prefix = base.replace(/\/+$/, '');

  return (tree, file) => {
    const from = file?.path ?? file?.history?.[0];
    if (!from) return;
    const fromDir = dirname(resolve(from));

    const rewriteLink = (node) => {
      const url = node.url;
      if (!url || isExternal(url) || url.startsWith('#')) return;
      if (url.startsWith('/')) {
        if (prefix && !url.startsWith(`${prefix}/`)) node.url = `${prefix}${url}`;
        return;
      }

      const hashAt = url.search(/[?#]/);
      const target = hashAt === -1 ? url : url.slice(0, hashAt);
      const hash = hashAt === -1 ? '' : url.slice(hashAt);
      if (!target) return;

      const abs = resolve(fromDir, target);
      const relDocs = relative(DOCS_ROOT, abs);

      if (!relDocs.startsWith('..') && target.endsWith('.md')) {
        const parts = relDocs.split(sep);
        const fileName = parts[parts.length - 1];
        if (fileName === 'README.md') {
          const locale = parts.length > 1 && NON_EN.has(parts[0]) ? parts[0] : '';
          node.url = `${prefix}${locale ? `/${locale}` : ''}/` + hash;
          return;
        }
        const slug = fileName.replace(/\.md$/, '');
        if (parts.length === 2 && NON_EN.has(parts[0])) {
          node.url = `${prefix}/${parts[0]}/docs/${slug}${hash}`;
          return;
        }
        if (parts.length === 1) {
          node.url = `${prefix}/docs/${slug}${hash}`;
          return;
        }
      }

      const relRepo = relative(REPO_ROOT, abs);
      if (!relRepo.startsWith('..')) {
        node.url = `${repo}/blob/main/${relRepo.split(sep).join('/')}${hash}`;
      }
    };

    const rewriteDiagram = (parent, idx, node) => {
      const url = node.url;
      if (!url || isExternal(url) || !url.endsWith('.svg')) return;
      const file = basename(url);
      const darkFile = file.replace(/\.svg$/, '-dark.svg');
      const alt = escapeAttr(node.alt || file.replace(/\.svg$/, ''));
      const lightSrc = `${prefix}/diagrams/${file}`;
      const darkSrc = `${prefix}/diagrams/${darkFile}`;

      parent.children[idx] = {
        type: 'html',
        value: `<figure class="diagram-scroll"><img class="diagram diagram--light" src="${lightSrc}" alt="${alt}" loading="lazy" /><img class="diagram diagram--dark" src="${darkSrc}" alt="${alt}" loading="lazy" /></figure>`,
      };
    };

    const walk = (node) => {
      if (!node.children) return;
      for (let i = 0; i < node.children.length; i++) {
        const child = node.children[i];
        if (child.type === 'link' || child.type === 'definition') {
          rewriteLink(child);
        } else if (child.type === 'image') {
          rewriteDiagram(node, i, child);
          continue;
        }
        walk(child);
      }
    };
    walk(tree);
  };
}
