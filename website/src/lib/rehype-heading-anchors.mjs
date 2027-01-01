// Appends a subtle `#` anchor link to every H2 and H3 heading with an `id`.
export function rehypeHeadingAnchors() {
  return (tree) => {
    const walk = (node) => {
      if (node.type === 'element' && (node.tagName === 'h2' || node.tagName === 'h3')) {
        const id = node.properties?.id;
        if (typeof id === 'string' && id.length > 0) {
          node.children = node.children ?? [];
          node.children.push({
            type: 'element',
            tagName: 'a',
            properties: {
              href: `#${id}`,
              className: ['heading-anchor'],
              'aria-label': 'Link to this section',
            },
            children: [{ type: 'text', value: '#' }],
          });
        }
      }
      for (const child of node.children ?? []) walk(child);
    };
    walk(tree);
  };
}
