// Strips the leading H1 from Markdown bodies so DocsLayout renders a single
// styled page header from frontmatter `title`, while keeping H1 intact on GitHub.
export function remarkStripTitle() {
  return (tree) => {
    const first = tree.children?.[0];
    if (first?.type === 'heading' && first.depth === 1) {
      tree.children.shift();
    }
  };
}
