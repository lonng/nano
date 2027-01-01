import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { REPO_URL, SITE_URL } from './site';

export type SkillCategory = 'app-dev' | 'contributor';

export interface SkillMeta {
  name: string;
  description: string;
  category: SkillCategory;
  repoPath: string;
  skillUrl: string;
  githubUrl: string;
  references: string[];
  rawContent: string;
}

const APP_DEV_SKILLS = new Set(['nano-app-dev', 'nano-cluster-architect']);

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

export function getSkills(): SkillMeta[] {
  const repoRoot = resolve(process.cwd(), '..');
  const skillsRoot = join(repoRoot, 'skills');
  if (!existsSync(skillsRoot)) return [];

  const entries = readdirSync(skillsRoot)
    .filter((entry) => statSync(join(skillsRoot, entry)).isDirectory())
    .sort();

  const skills: SkillMeta[] = [];
  for (const dirName of entries) {
    const skillFile = join(skillsRoot, dirName, 'SKILL.md');
    if (!existsSync(skillFile)) continue;
    const rawContent = readFileSync(skillFile, 'utf8');
    const fm = parseFrontmatter(rawContent);
    const name = fm.name || dirName;
    const description = fm.description || '';
    const refDir = join(skillsRoot, dirName, 'references');
    const references = existsSync(refDir)
      ? readdirSync(refDir)
          .filter((f) => f.endsWith('.md'))
          .sort()
          .map((f) => `skills/${dirName}/references/${f}`)
      : [];

    skills.push({
      name,
      description,
      category: APP_DEV_SKILLS.has(name) ? 'app-dev' : 'contributor',
      repoPath: `skills/${dirName}/SKILL.md`,
      skillUrl: `${SITE_URL}/skills/${name}.md`,
      githubUrl: `${REPO_URL}/blob/main/skills/${dirName}/SKILL.md`,
      references,
      rawContent,
    });
  }

  return skills;
}
