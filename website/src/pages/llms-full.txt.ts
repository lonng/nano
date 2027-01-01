import type { APIRoute } from 'astro';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { getDocs } from '../lib/docs';
import { SITE_TITLE, SITE_URL } from '../lib/site';

export const GET: APIRoute = async () => {
  const docs = await getDocs('en');
  const sections = docs.map((p) => {
    const raw = readFileSync(resolve(process.cwd(), '..', p.sourcePath), 'utf8').replace(/^---[\s\S]*?---\s*/, '');
    return `<!-- Source: ${SITE_URL}/docs/${p.slug} -->\n\n${raw.trim()}`;
  });
  const body = `# ${SITE_TITLE} — Complete Documentation\n\n${sections.join('\n\n---\n\n')}\n`;
  return new Response(body, {
    headers: { 'Content-Type': 'text/plain; charset=utf-8' },
  });
};
