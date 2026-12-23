import { Glob } from 'bun';
import { readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dir, '../build/client');
const pages = new Map<string, Set<string>>();
const links: { from: string; path: string; fragment: string }[] = [];
const broken = new Map<string, Set<string>>();
const misnamed = new Set<string>();

for (const file of new Glob('**/*.html').scanSync(root)) {
  const html = readFileSync(join(root, file), 'utf8');
  const route = `/${file}`.replace(/\/index\.html$/, '') || '/';
  pages.set(route, new Set(Array.from(html.matchAll(/\sid="([^"]+)"/g), (m) => m[1]!)));
  for (const [, raw] of html.replaceAll(/<use\s[^>]*>/g, '').matchAll(/\s(?:href|src)="((?:\/(?!\/)|#)[^"]*)"/g)) {
    const url = new URL(raw!, `https://site.local${route}`);
    const path = decodeURIComponent(url.pathname).replace(/\/$/, '') || '/';
    links.push({ from: file, path, fragment: decodeURIComponent(url.hash.slice(1)) });
  }
  for (const [, inner] of html.matchAll(/<a\s[^>]*href="(?:\/(?!\/)|#)[^"]*"[^>]*>([\s\S]*?)<\/a>/g)) {
    const words = inner!.replace(/<[^>]+>/g, '').trim();
    if (/^\d\d |\.md\b/.test(words)) misnamed.add(`${words}  (in ${file})`);
  }
}

let anchors = 0;
for (const { from, path, fragment } of links) {
  const ids = pages.get(path);
  if (fragment) anchors++;
  if (ids ? !fragment || ids.has(fragment) : statSync(join(root, path), { throwIfNoEntry: false })?.isFile()) continue;
  const target = fragment ? `${path}#${fragment}` : path;
  if (!broken.has(target)) broken.set(target, new Set());
  broken.get(target)!.add(from);
}

for (const [path, from] of broken) console.error(`broken: ${path}  (from ${[...from].slice(0, 3).join(', ')}${from.size > 3 ? ', ...' : ''})`);
for (const words of misnamed) console.error(`a link is called after a file and not after its page: ${words}`);
console.log(`${links.length} internal links checked, including ${anchors} anchors, ${broken.size} broken, ${misnamed.size} without the title of their page`);
process.exit(broken.size || misnamed.size ? 1 : 0);
