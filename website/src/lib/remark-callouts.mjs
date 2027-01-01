// Renders GitHub-style alerts (`> [!NOTE]`, `> [!TIP]`, `> [!IMPORTANT]`,
// `> [!WARNING]`, `> [!CAUTION]`) as styled callout boxes in all 6 locales.
const LABELS = {
  en: { note: 'Note', tip: 'Tip', important: 'Important', warning: 'Warning', caution: 'Caution' },
  'zh-CN': { note: '说明', tip: '提示', important: '重要', warning: '警告', caution: '注意' },
  'zh-TW': { note: '說明', tip: '提示', important: '重要', warning: '警告', caution: '注意' },
  ja: { note: '補足', tip: 'ヒント', important: '重要', warning: '警告', caution: '注意' },
  ko: { note: '참고', tip: '팁', important: '중요', warning: '경고', caution: '주의' },
  es: { note: 'Nota', tip: 'Consejo', important: 'Importante', warning: 'Advertencia', caution: 'Precaución' },
};

const MARKER = /^\[!(note|tip|important|warning|caution)\][ \t]*(?:\r?\n|$)/i;

function detectLocale(filePath) {
  for (const code of ['zh-CN', 'zh-TW', 'ja', 'ko', 'es']) {
    if (filePath.includes(`/${code}/`) || filePath.includes(`\\${code}\\`)) return code;
  }
  return 'en';
}

export function remarkCallouts() {
  return (tree, file) => {
    const p = file?.path ?? file?.history?.[0] ?? '';
    const labels = LABELS[detectLocale(p)] ?? LABELS.en;

    const walk = (node) => {
      for (const child of node.children ?? []) walk(child);
      if (node.type !== 'blockquote') return;

      const first = node.children?.[0];
      const text = first?.type === 'paragraph' ? first.children?.[0] : undefined;
      if (text?.type !== 'text') return;
      const match = MARKER.exec(text.value);
      if (!match) return;

      const kind = match[1].toLowerCase();
      text.value = text.value.slice(match[0].length);
      if (text.value === '') first.children.shift();
      if (first.children[0]?.type === 'break') first.children.shift();
      if (first.children.length === 0) node.children.shift();

      node.data = {
        ...node.data,
        hName: 'aside',
        hProperties: { className: ['callout', `callout--${kind}`] },
      };
      node.children.unshift({
        type: 'paragraph',
        data: { hProperties: { className: ['callout__title'] } },
        children: [{ type: 'text', value: labels[kind] }],
      });
    };
    walk(tree);
  };
}
