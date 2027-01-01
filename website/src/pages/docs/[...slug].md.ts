import type { APIRoute } from 'astro';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { getDocs, type DocPage } from '../../lib/docs';

export async function getStaticPaths() {
  const docs = await getDocs('en');
  return docs.map((page) => ({
    params: { slug: page.slug },
    props: { page },
  }));
}

export const GET: APIRoute = ({ props }) => {
  const page = props.page as DocPage;
  const body = readFileSync(resolve(process.cwd(), '..', page.sourcePath), 'utf8');
  return new Response(body, {
    headers: { 'Content-Type': 'text/markdown; charset=utf-8' },
  });
};
