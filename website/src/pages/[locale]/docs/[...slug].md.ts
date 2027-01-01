import type { APIRoute } from 'astro';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { getDocs, type DocPage } from '../../../lib/docs';
import { NON_DEFAULT_LOCALES } from '../../../lib/site';

export async function getStaticPaths() {
  const paths = [];
  for (const locale of NON_DEFAULT_LOCALES) {
    const docs = await getDocs(locale);
    for (const page of docs) {
      paths.push({
        params: { locale, slug: page.slug },
        props: { page },
      });
    }
  }
  return paths;
}

export const GET: APIRoute = ({ props }) => {
  const page = props.page as DocPage;
  const body = readFileSync(resolve(process.cwd(), '..', page.sourcePath), 'utf8');
  return new Response(body, {
    headers: { 'Content-Type': 'text/markdown; charset=utf-8' },
  });
};
