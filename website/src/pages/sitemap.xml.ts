import type { APIRoute } from 'astro';
import { getDocs } from '../lib/docs';
import { LOCALES, SITE_URL } from '../lib/site';

export const GET: APIRoute = async () => {
  const urls: string[] = [];
  for (const loc of LOCALES) {
    const prefix = loc.code === 'en' ? '' : `/${loc.code}`;
    urls.push(`${SITE_URL}${prefix || '/'}`);
    urls.push(`${SITE_URL}${prefix}/releases`);
    const docs = await getDocs(loc.code);
    for (const page of docs) {
      urls.push(`${SITE_URL}${page.route}`);
    }
  }
  const xml = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ...urls.map((u) => `  <url><loc>${u}</loc></url>`),
    '</urlset>',
    '',
  ].join('\n');
  return new Response(xml, {
    headers: { 'Content-Type': 'application/xml; charset=utf-8' },
  });
};
