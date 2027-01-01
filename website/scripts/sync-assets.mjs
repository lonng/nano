import { cpSync, existsSync, mkdirSync, readdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = resolve(root, '..');
const targetDir = join(root, 'public', 'diagrams');

mkdirSync(targetDir, { recursive: true });

// Sync architecture SVGs from repo media/
for (const name of ['architecture.svg', 'architecture-dark.svg']) {
  const src = join(repoRoot, 'media', name);
  if (existsSync(src)) {
    cpSync(src, join(targetDir, name));
  }
}

// Sync protocol SVGs from repo docs/images/
const imagesDir = join(repoRoot, 'docs', 'images');
if (existsSync(imagesDir)) {
  for (const file of readdirSync(imagesDir)) {
    if (file.endsWith('.svg')) {
      cpSync(join(imagesDir, file), join(targetDir, file));
    }
  }
}
