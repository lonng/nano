import { describe, expect, test } from 'bun:test';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';

const SITE_ROOT = resolve(dirname(import.meta.dir));
const REPO_ROOT = resolve(SITE_ROOT, '..');
const DOCS_ROOT = join(REPO_ROOT, 'docs');
const DIST_ROOT = join(SITE_ROOT, 'dist');

const NON_EN_LOCALES = ['zh-CN', 'zh-TW', 'ja', 'ko', 'es'] as const;
const EXPECTED_GUIDES = [
  'clustering.md',
  'communication_protocol.md',
  'configuration_reference.md',
  'design_patterns.md',
  'get_started.md',
  'observability_and_operations.md',
  'route_compression.md',
  'transports_and_security.md',
];

function parseFrontmatter(content: string): Record<string, string> {
  const match = /^---\r?\n([\s\S]*?)\r?\n---/.exec(content);
  if (!match) return {};
  const map: Record<string, string> = {};
  for (const line of match[1].split(/\r?\n/)) {
    const kv = /^([a-zA-Z0-9_-]+):\s*(.+)$/.exec(line.trim());
    if (kv) map[kv[1]] = kv[2].replace(/^["']|["']$/g, '');
  }
  return map;
}

describe('Multilingual documentation parity (6 locales)', () => {
  test('English docs/ has all 8 canonical guides with valid frontmatter', () => {
    const files = readdirSync(DOCS_ROOT).filter((f) => f.endsWith('.md')).sort();
    expect(files).toEqual(EXPECTED_GUIDES);
    for (const file of EXPECTED_GUIDES) {
      const fm = parseFrontmatter(readFileSync(join(DOCS_ROOT, file), 'utf8'));
      expect(fm.title?.length).toBeGreaterThan(0);
      expect(fm.description?.length).toBeGreaterThan(0);
      expect(['start', 'protocol', 'production', 'reference']).toContain(fm.group);
      expect(Number.isFinite(Number(fm.order))).toBe(true);
    }
  });

  for (const locale of NON_EN_LOCALES) {
    test(`docs/${locale}/ mirrors README.md + all 8 guides with matching group/order`, () => {
      const dir = join(DOCS_ROOT, locale);
      expect(existsSync(join(dir, 'README.md'))).toBe(true);
      const guides = readdirSync(dir).filter((f) => f.endsWith('.md') && f !== 'README.md').sort();
      expect(guides).toEqual(EXPECTED_GUIDES);

      for (const file of EXPECTED_GUIDES) {
        const enFm = parseFrontmatter(readFileSync(join(DOCS_ROOT, file), 'utf8'));
        const locFm = parseFrontmatter(readFileSync(join(dir, file), 'utf8'));
        expect(locFm.title?.length).toBeGreaterThan(0);
        expect(locFm.description?.length).toBeGreaterThan(0);
        expect(locFm.group).toBe(enFm.group);
        expect(locFm.order).toBe(enFm.order);
      }
    });
  }

  test('all relative markdown links in README.md and docs/ resolve to existing repo files', () => {
    const mdFiles = [
      join(REPO_ROOT, 'README.md'),
      ...EXPECTED_GUIDES.map((f) => join(DOCS_ROOT, f)),
      ...NON_EN_LOCALES.flatMap((loc) => [
        join(DOCS_ROOT, loc, 'README.md'),
        ...EXPECTED_GUIDES.map((f) => join(DOCS_ROOT, loc, f)),
      ]),
    ];

    const broken: string[] = [];
    const linkRe = /!?\[[^\]]*\]\(([^)]+)\)/g;

    for (const file of mdFiles) {
      // Strip fenced code blocks before scanning links.
      const text = readFileSync(file, 'utf8').replace(/```[\s\S]*?```/g, '');
      const baseDir = dirname(file);
      for (const m of text.matchAll(linkRe)) {
        const raw = m[1].trim().split(/\s+/)[0];
        if (!raw || raw.startsWith('#') || /^[a-z][a-z\d+.-]*:/i.test(raw)) continue;
        const target = raw.split(/[?#]/)[0];
        if (!target) continue;
        const abs = resolve(baseDir, target);
        if (!existsSync(abs)) {
          broken.push(`${file.replace(REPO_ROOT + '/', '')} -> ${raw}`);
        }
      }
    }
    expect(broken).toEqual([]);
  });
});

function walkHtml(dir: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) out.push(...walkHtml(full));
    else if (entry.endsWith('.html')) out.push(full);
  }
  return out;
}

describe('Built static site (dist/) integrity', () => {
  test('dist/ exists with all 6 locale homes, docs, releases, llms.txt, sitemap.xml, and Pagefind index', () => {
    expect(existsSync(DIST_ROOT)).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'index.html'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'releases', 'index.html')) || existsSync(join(DIST_ROOT, 'releases.html'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'llms.txt'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'llms-full.txt'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'sitemap.xml'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'robots.txt'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'pagefind', 'pagefind-ui.js'))).toBe(true);

    for (const loc of NON_EN_LOCALES) {
      const homeOk = existsSync(join(DIST_ROOT, loc, 'index.html')) || existsSync(join(DIST_ROOT, `${loc}.html`));
      expect(homeOk).toBe(true);
    }
  });

  test('zero broken internal href/src references in dist/ HTML files', () => {
    const htmlFiles = walkHtml(DIST_ROOT);
    expect(htmlFiles.length).toBeGreaterThanOrEqual(54);

    const broken: string[] = [];
    const attrRe = /\b(?:href|src)="(\/[^"]*)"/g;

    for (const file of htmlFiles) {
      const html = readFileSync(file, 'utf8');
      for (const m of html.matchAll(attrRe)) {
        const raw = m[1];
        if (raw.startsWith('//')) continue;
        const clean = raw.split(/[?#]/)[0];
        if (!clean || clean === '/') continue;

        const rel = clean.replace(/^\/+/, '');
        const candidates = [
          join(DIST_ROOT, rel),
          join(DIST_ROOT, `${rel}.html`),
          join(DIST_ROOT, rel, 'index.html'),
        ];
        if (!candidates.some((c) => existsSync(c))) {
          broken.push(`${file.replace(DIST_ROOT + '/', '')} -> ${raw}`);
        }
      }
    }
    expect(broken).toEqual([]);
  });
});
