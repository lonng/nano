import { expect, test } from 'bun:test';
import { optimize } from 'svgo';

// Astro currently pulls in SVGO 4.1, which still requests the old selector
// stack. Check *every* locked copy, including nested resolutions.
test('SVG selector dependencies meet the patched version floors', async () => {
  const lock = Bun.JSONC.parse(await Bun.file(import.meta.dir + '/../bun.lock').text());
  for (const [pkg, floor] of Object.entries({ 'css-what': '8.1.0', domutils: '4.1.0' })) {
    const specs = (Object.values(lock.packages) as [string, ...unknown[]][])
      .map(([spec]) => spec).filter(spec => spec.startsWith(pkg + '@'));
    expect(specs.length).toBeGreaterThan(0);
    for (const spec of specs) {
      expect(Bun.semver.satisfies(spec.slice(pkg.length + 1), '>=' + floor)).toBe(true);
    }
  }
});

test('SVGO still matches nested selectors and preserves the other shapes', () => {
  const svg = '<svg xmlns="http://www.w3.org/2000/svg"><style>g > rect.highlight {fill:red}</style>' +
    '<g><rect class="highlight" width="5" height="8"/><circle r="5"/></g></svg>';
  const { data } = optimize(svg, { plugins: ['inlineStyles'] });
  expect(data).toMatch(/<rect[^>]+style="fill:red"/);
  expect(data).toContain('<circle r="5"');
  expect(data).not.toContain('<style>');
});
