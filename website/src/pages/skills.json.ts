import type { APIRoute } from 'astro';
import { getSkills } from '../lib/skills';
import { ECOSYSTEM_URL, REPO_URL, SITE_DESCRIPTION, SITE_TITLE, SITE_URL } from '../lib/site';

export const GET: APIRoute = () => {
  const skills = getSkills().map(({ rawContent: _raw, ...meta }) => meta);
  const payload = {
    name: SITE_TITLE,
    description: SITE_DESCRIPTION,
    website: SITE_URL,
    repository: REPO_URL,
    ecosystem: ECOSYSTEM_URL,
    agentsUrl: `${SITE_URL}/agents.md`,
    llmsUrl: `${SITE_URL}/llms.txt`,
    llmsFullUrl: `${SITE_URL}/llms-full.txt`,
    installCommand: 'npx skills add nano-ecosystem/nano',
    skills,
  };
  return new Response(`${JSON.stringify(payload, null, 2)}\n`, {
    headers: { 'Content-Type': 'application/json; charset=utf-8' },
  });
};
