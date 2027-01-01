import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

export interface ReleaseSection {
  heading: string;
  items: string[];
}

export interface ReleaseEntry {
  version: string;
  date?: string;
  sections: ReleaseSection[];
}

export function loadReleases(): ReleaseEntry[] {
  const changelogPath = resolve(process.cwd(), '..', 'CHANGELOG.md');
  const raw = readFileSync(changelogPath, 'utf8');
  const lines = raw.split(/\r?\n/);

  const releases: ReleaseEntry[] = [];
  let current: ReleaseEntry | null = null;
  let currentSection: ReleaseSection | null = null;

  for (const line of lines) {
    const verMatch = /^## \[([^\]]+)\](?:\s*-\s*(\S+))?/.exec(line);
    if (verMatch) {
      current = { version: verMatch[1], date: verMatch[2], sections: [] };
      currentSection = null;
      releases.push(current);
      continue;
    }
    if (!current) continue;
    if (/^\[v[^\]]+\]:/.test(line)) break;

    const secMatch = /^###\s+(.+)$/.exec(line);
    if (secMatch) {
      currentSection = { heading: secMatch[1].trim(), items: [] };
      current.sections.push(currentSection);
      continue;
    }

    const itemMatch = /^\s*-\s+(.+)$/.exec(line);
    if (itemMatch) {
      if (!currentSection) {
        currentSection = { heading: 'Changes', items: [] };
        current.sections.push(currentSection);
      }
      currentSection.items.push(itemMatch[1].trim());
    }
  }

  return releases;
}
