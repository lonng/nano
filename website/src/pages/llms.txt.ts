import type { APIRoute } from 'astro';
import { getDocs } from '../lib/docs';
import { REPO_URL, SITE_DESCRIPTION, SITE_TITLE, SITE_URL } from '../lib/site';

export const GET: APIRoute = async () => {
  const docs = await getDocs('en');
  const lines = [
    `# ${SITE_TITLE}`,
    '',
    `> ${SITE_DESCRIPTION}`,
    '',
    `- Website: ${SITE_URL}`,
    `- Repository: ${REPO_URL}`,
    `- Full documentation bundle: ${SITE_URL}/llms-full.txt`,
    '',
    '## Documentation (English)',
    '',
    ...docs.map((p) => `- [${p.title}](${SITE_URL}/docs/${p.slug}.md): ${p.description}`),
    '',
    '## Available Locales',
    '',
    '- English: /docs/get_started',
    '- Simplified Chinese (zh-CN): /zh-CN/docs/get_started',
    '- Traditional Chinese (zh-TW): /zh-TW/docs/get_started',
    '- Japanese (ja): /ja/docs/get_started',
    '- Korean (ko): /ko/docs/get_started',
    '- Spanish (es): /es/docs/get_started',
    '',
  ];
  return new Response(lines.join('\n'), {
    headers: { 'Content-Type': 'text/plain; charset=utf-8' },
  });
};
