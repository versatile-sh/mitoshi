import { Glob } from 'bun';
import { readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dir, '../build/client');
const isFile = (p: string) => {
  try {
    return statSync(join(root, p)).isFile();
  } catch {
    return false;
  }
};
const exists = (path: string) => [path, `${path}/index.html`].some(isFile);
const broken = new Map<string, Set<string>>();
let checked = 0;

for (const file of new Glob('**/*.html').scanSync(root)) {
  if (file === '__spa-fallback.html') continue;
  const html = readFileSync(join(root, file), 'utf8');
  for (const [, raw] of html.matchAll(/(?:href|src)="(\/[^"#?]*)/g)) {
    const path = decodeURIComponent(raw!).replace(/\/$/, '') || '/index.html';
    checked++;
    if (!exists(path)) broken.set(path, (broken.get(path) ?? new Set()).add(file));
  }
}

for (const [path, from] of broken) console.error(`broken: ${path}  (from ${[...from].slice(0, 3).join(', ')}${from.size > 3 ? ', ...' : ''})`);
console.log(`${checked} internal links checked, ${broken.size} broken`);
process.exit(broken.size ? 1 : 0);
