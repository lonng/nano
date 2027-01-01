import { getCollection, type CollectionEntry } from 'astro:content';
import { LOCALES, localeDocHref, type Locale } from './site';

export const GROUP_ORDER = ['start', 'protocol', 'production', 'reference'] as const;
export type DocGroup = (typeof GROUP_ORDER)[number];

export interface DocPage {
  locale: Locale;
  slug: string;
  title: string;
  description: string;
  group: DocGroup;
  order: number;
  href: string;
  route: string;
  sourcePath: string;
  entry: CollectionEntry<`docs-${Locale}`>;
}

function collectionName(locale: Locale): `docs-${Locale}` {
  return `docs-${locale}`;
}

export async function getDocs(locale: Locale): Promise<DocPage[]> {
  const entries = await getCollection(collectionName(locale));
  const pages: DocPage[] = entries.map((entry) => {
    const slug = entry.id;
    const route = locale === 'en' ? `/docs/${slug}` : `/${locale}/docs/${slug}`;
    const sourcePath = locale === 'en' ? `docs/${slug}.md` : `docs/${locale}/${slug}.md`;
    return {
      locale,
      slug,
      title: entry.data.title,
      description: entry.data.description,
      group: entry.data.group,
      order: entry.data.order,
      href: localeDocHref(locale, slug),
      route,
      sourcePath,
      entry,
    };
  });

  pages.sort((a, b) => {
    const ga = GROUP_ORDER.indexOf(a.group);
    const gb = GROUP_ORDER.indexOf(b.group);
    if (ga !== gb) return ga - gb;
    if (a.order !== b.order) return a.order - b.order;
    return a.slug.localeCompare(b.slug);
  });

  return pages;
}

export async function getDocAlternates(slug: string): Promise<Record<Locale, string>> {
  const out = {} as Record<Locale, string>;
  for (const loc of LOCALES) {
    out[loc.code] = loc.code === 'en' ? `/docs/${slug}` : `/${loc.code}/docs/${slug}`;
  }
  return out;
}

export function getHomeAlternates(): Record<Locale, string> {
  const out = {} as Record<Locale, string>;
  for (const loc of LOCALES) {
    out[loc.code] = loc.code === 'en' ? '/' : `/${loc.code}`;
  }
  return out;
}
