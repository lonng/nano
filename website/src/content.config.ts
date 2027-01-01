import { defineCollection, z } from 'astro:content';
import { glob } from 'astro/loaders';

const docSchema = z.object({
  title: z.string().min(1),
  description: z.string().min(1),
  group: z.enum(['start', 'protocol', 'production', 'reference']),
  order: z.number(),
});

function docsCollection(base: string) {
  return defineCollection({
    // Exclude README.md (which is for GitHub browsing) and load the 8 canonical guides.
    loader: glob({
      pattern: ['!README.md', '*.md'],
      base,
      generateId: ({ entry }) => entry.replace(/\.md$/, ''),
    }),
    schema: docSchema,
  });
}

export const collections = {
  'docs-en': docsCollection('../docs'),
  'docs-zh-CN': docsCollection('../docs/zh-CN'),
  'docs-zh-TW': docsCollection('../docs/zh-TW'),
  'docs-ja': docsCollection('../docs/ja'),
  'docs-ko': docsCollection('../docs/ko'),
  'docs-es': docsCollection('../docs/es'),
};
