import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { createMarkdownProcessor } from '@astrojs/markdown-remark';
import { REPO_URL } from './site';

export interface ReleaseEntry {
  version: string;
  date?: string;
  bodyHtml: string;
}

interface RawReleaseEntry {
  version: string;
  date?: string;
  markdown: string;
}

function linkifyIssueRefs(markdown: string): string {
  const lines = markdown.split(/\r?\n/);
  let inFence = false;
  const issueRefRe = /(?<=[\s(,])#(\d+)\b/g;

  return lines
    .map((line) => {
      if (/^\s*```/.test(line)) {
        inFence = !inFence;
        return line;
      }
      if (inFence) return line;

      // Split on inline code spans so backticked snippets are never rewritten.
      const parts = line.split(/(`[^`]*`)/g);
      return parts
        .map((part, idx) => {
          if (idx % 2 === 1) return part;
          return part.replace(issueRefRe, `[#$1](${REPO_URL}/issues/$1)`);
        })
        .join('');
    })
    .join('\n');
}

function parseChangelog(raw: string): { entries: RawReleaseEntry[]; refDefs: string } {
  const lines = raw.split(/\r?\n/);
  const entries: RawReleaseEntry[] = [];
  const refDefLines: string[] = [];

  let current: { version: string; date?: string; lines: string[] } | null = null;
  let inRefDefs = false;

  for (const line of lines) {
    if (/^\[[^\]]+\]:\s+\S+/.test(line)) {
      inRefDefs = true;
      refDefLines.push(line);
      continue;
    }
    if (inRefDefs) {
      if (line.trim() !== '') refDefLines.push(line);
      continue;
    }

    const verMatch = /^## \[([^\]]+)\](?:\s*-\s*(\S+))?/.exec(line);
    if (verMatch) {
      if (current) {
        entries.push({
          version: current.version,
          date: current.date,
          markdown: current.lines.join('\n').trim(),
        });
      }
      current = { version: verMatch[1], date: verMatch[2], lines: [] };
      continue;
    }

    if (current) {
      current.lines.push(line);
    }
  }

  if (current) {
    entries.push({
      version: current.version,
      date: current.date,
      markdown: current.lines.join('\n').trim(),
    });
  }

  return { entries, refDefs: refDefLines.join('\n') };
}

let cachedReleases: Promise<ReleaseEntry[]> | null = null;

export function loadReleases(): Promise<ReleaseEntry[]> {
  if (cachedReleases) return cachedReleases;

  cachedReleases = (async () => {
    const changelogPath = resolve(process.cwd(), '..', 'CHANGELOG.md');
    const raw = readFileSync(changelogPath, 'utf8');
    const { entries, refDefs } = parseChangelog(raw);

    const processor = await createMarkdownProcessor({
      gfm: true,
      shikiConfig: {
        themes: {
          light: 'github-light',
          dark: 'github-dark-dimmed',
        },
        defaultColor: false,
      },
    });

    const rendered: ReleaseEntry[] = [];
    for (const entry of entries) {
      const source = refDefs ? `${entry.markdown}\n\n${refDefs}` : entry.markdown;
      const { code } = await processor.render(linkifyIssueRefs(source));
      const idPrefix = entry.version.replace(/[^a-zA-Z0-9_-]/g, '-');
      const scopedHtml = code.replace(/<(h[1-6])\s+id="([^"]+)"/g, `<$1 id="${idPrefix}-$2"`);
      rendered.push({
        version: entry.version,
        date: entry.date,
        bodyHtml: scopedHtml,
      });
    }

    return rendered;
  })();

  return cachedReleases;
}
