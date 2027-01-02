import { describe, expect, test } from 'bun:test';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';

const SITE_ROOT = resolve(dirname(import.meta.dir));
const REPO_ROOT = resolve(SITE_ROOT, '..');
const DOCS_ROOT = join(REPO_ROOT, 'docs');
const DEV_DOCS_ROOT = join(DOCS_ROOT, 'dev');
const SKILLS_ROOT = join(REPO_ROOT, 'skills');
const DIST_ROOT = join(SITE_ROOT, 'dist');

const NON_EN_LOCALES = ['zh-CN', 'zh-TW', 'ja', 'ko', 'es'] as const;
const EXPECTED_GUIDES = [
  'cli.md',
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

function walkFiles(dir: string, ext: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) out.push(...walkFiles(full, ext));
    else if (entry.endsWith(ext)) out.push(full);
  }
  return out;
}

function findBrokenRelativeLinks(mdFiles: string[]): string[] {
  const broken: string[] = [];
  const linkRe = /!?\[[^\]]*\]\(([^)]+)\)/g;

  for (const file of mdFiles) {
    // Strip fenced code blocks and inline code spans (e.g. Go generic calls like
    // `NewActor[K, S](factory)`) before scanning Markdown links.
    const text = readFileSync(file, 'utf8')
      .replace(/```[\s\S]*?```/g, '')
      .replace(/`[^`\n]+`/g, '');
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
  return broken;
}

describe('Multilingual documentation parity (6 locales)', () => {
  test('English docs/ has all 9 canonical guides with valid frontmatter', () => {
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
    test(`docs/${locale}/ mirrors README.md + all 9 guides with matching group/order`, () => {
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

    expect(findBrokenRelativeLinks(mdFiles)).toEqual([]);
  });
});

describe('AI entry points, docs/dev/, and Agent Skills integrity', () => {
  test('root AI entry points and catalogs exist', () => {
    expect(existsSync(join(REPO_ROOT, 'AGENTS.md'))).toBe(true);
    expect(existsSync(join(REPO_ROOT, 'CLAUDE.md'))).toBe(true);
    expect(existsSync(join(REPO_ROOT, '.github', 'copilot-instructions.md'))).toBe(true);
    expect(existsSync(join(DEV_DOCS_ROOT, 'README.md'))).toBe(true);
    expect(existsSync(join(SKILLS_ROOT, 'README.md'))).toBe(true);

    const claudeMd = readFileSync(join(REPO_ROOT, 'CLAUDE.md'), 'utf8').trim();
    expect(claudeMd).toBe('@AGENTS.md');
  });

  test('every skill under skills/ has valid SKILL.md frontmatter and is indexed in AGENTS.md and skills/README.md', () => {
    const skillDirs = readdirSync(SKILLS_ROOT)
      .filter((entry) => statSync(join(SKILLS_ROOT, entry)).isDirectory())
      .sort();

    expect(skillDirs.length).toBeGreaterThanOrEqual(6);

    const agentsMd = readFileSync(join(REPO_ROOT, 'AGENTS.md'), 'utf8');
    const skillsReadme = readFileSync(join(SKILLS_ROOT, 'README.md'), 'utf8');

    for (const dirName of skillDirs) {
      const skillPath = join(SKILLS_ROOT, dirName, 'SKILL.md');
      expect(existsSync(skillPath)).toBe(true);

      const content = readFileSync(skillPath, 'utf8');
      const fm = parseFrontmatter(content);
      expect(fm.name).toBe(dirName);
      expect(fm.description?.length).toBeGreaterThan(20);

      const body = content.replace(/^---\r?\n[\s\S]*?\r?\n---/, '').trim();
      expect(body.length).toBeGreaterThan(100);

      expect(agentsMd).toContain(`skills/${dirName}/SKILL.md`);
      expect(skillsReadme).toContain(`${dirName}/SKILL.md`);
    }
  });

  test('zero broken relative links across AGENTS.md, CONTRIBUTING.md, Copilot instructions, docs/dev/, and skills/', () => {
    const aiFiles = [
      join(REPO_ROOT, 'AGENTS.md'),
      join(REPO_ROOT, 'CONTRIBUTING.md'),
      join(REPO_ROOT, '.github', 'copilot-instructions.md'),
      ...walkFiles(DEV_DOCS_ROOT, '.md'),
      ...walkFiles(SKILLS_ROOT, '.md'),
    ];

    expect(findBrokenRelativeLinks(aiFiles)).toEqual([]);
  });
});

describe('Built static site (dist/) integrity', () => {
  test('dist/ exists with all 6 locale homes, docs, releases, llms.txt, AI endpoints, sitemap.xml, and Pagefind index', () => {
    expect(existsSync(DIST_ROOT)).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'index.html'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'releases', 'index.html')) || existsSync(join(DIST_ROOT, 'releases.html'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'llms.txt'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'llms-full.txt'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'agents.md'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'skills.json'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'sitemap.xml'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'robots.txt'))).toBe(true);
    expect(existsSync(join(DIST_ROOT, 'pagefind', 'pagefind-ui.js'))).toBe(true);

    for (const loc of NON_EN_LOCALES) {
      const homeOk = existsSync(join(DIST_ROOT, loc, 'index.html')) || existsSync(join(DIST_ROOT, `${loc}.html`));
      expect(homeOk).toBe(true);
    }

    const llmsTxt = readFileSync(join(DIST_ROOT, 'llms.txt'), 'utf8');
    expect(llmsTxt).toContain('https://nanogg.dev/agents.md');
    expect(llmsTxt).toContain('https://nanogg.dev/skills.json');
    expect(llmsTxt).toContain('https://github.com/nano-ecosystem');

    const manifest = JSON.parse(readFileSync(join(DIST_ROOT, 'skills.json'), 'utf8')) as {
      skills: Array<{ name: string; description: string; skillUrl: string }>;
    };
    const skillDirs = readdirSync(SKILLS_ROOT)
      .filter((entry) => statSync(join(SKILLS_ROOT, entry)).isDirectory())
      .sort();
    expect(manifest.skills.map((s) => s.name).sort()).toEqual(skillDirs);

    for (const dirName of skillDirs) {
      expect(existsSync(join(DIST_ROOT, 'skills', `${dirName}.md`))).toBe(true);
      expect(llmsTxt).toContain(`https://nanogg.dev/skills/${dirName}.md`);
    }
  });

  test('zero broken internal href/src references in dist/ HTML files', () => {
    const htmlFiles = walkFiles(DIST_ROOT, '.html');
    expect(htmlFiles.length).toBeGreaterThanOrEqual(60);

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

  test('/releases pages render CHANGELOG.md Markdown into HTML without raw Markdown syntax', () => {
    const releasePages = [
      join(DIST_ROOT, 'releases', 'index.html'),
      ...NON_EN_LOCALES.map((loc) => join(DIST_ROOT, loc, 'releases', 'index.html')),
    ];

    for (const page of releasePages) {
      expect(existsSync(page)).toBe(true);
      const html = readFileSync(page, 'utf8');
      expect(html).toContain('class="release-card__body doc-body"');
      expect(html).toContain('<strong>');
      expect(html).toContain('<code>AGENTS.md</code>');
      expect(html).toContain('https://github.com/nano-ecosystem/nano/issues/202');
      // Ensure raw Markdown tokens are never leaked verbatim inside list items.
      expect(html).not.toContain('<li>**');
      expect(html).not.toContain('**AI-Native');
      expect(html).not.toContain('`AGENTS.md`');
    }
  });
});

describe('Development and deployment workflows', () => {
  test('every published locale links runnable examples and separates plans from shipped features', () => {
    for (const locale of ['', ...NON_EN_LOCALES]) {
      const docs = join(DIST_ROOT, locale, 'docs');
      const cli = readFileSync(join(docs, 'cli.md'), 'utf8');
      const ops = readFileSync(join(docs, 'observability_and_operations.md'), 'utf8');
      expect(cli).toContain('https://nanogg.dev/skills/nano-app-dev.md');
      expect(cli).toContain('go test ./...');
      expect(ops).toContain('make e2e-examples-cluster');
      expect(ops).toContain('nano-client-go/releases/tag/');
      expect(cli).toContain('nano dev --mtls');
      expect(cli).toContain('--mtls-reset');
      expect(ops).toContain('WithClusterMTLS');
      expect(ops).toContain('clusterMTLS');
      for (const issue of [275, 277, 280]) {
        expect(ops).toContain(`https://github.com/nano-ecosystem/nano/issues/${issue}`);
      }
    }
  });
});
