import { Glob } from 'bun';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, pathIn } from '../src/languages';

const root = join(import.meta.dir, '../build/client');
const problems: string[] = [];
let pages = 0;

for (const language of languages) {
  const docs = pathIn(language, '/docs');
  for (const file of new Glob(`${docs.slice(1)}/**/index.html`).scanSync(root)) {
    const html = readFileSync(join(root, file), 'utf8');
    const start = html.indexOf('id="nd-sidebar"');
    if (start < 0) {
      problems.push(`${file}: no sidebar`);
      continue;
    }
    pages++;
    const side = html.slice(start, html.indexOf('</aside>', start));
    const hrefs = new Set<string>();
    for (const [, href, inner] of side.matchAll(/<a[^>]*href="(\/[^"]*)"[^>]*>([\s\S]*?)<\/a>/g)) {
      if (href !== docs && !href!.startsWith(`${docs}/`)) problems.push(`${file}: sidebar link ${href} leaves the docs in ${language.name}`);
      if (hrefs.has(href!)) problems.push(`${file}: ${href} is linked twice in the sidebar`);
      hrefs.add(href!);
      if (!existsSync(join(root, href!, 'index.html'))) problems.push(`${file}: sidebar link ${href} leads to no page`);
      if (!inner!.includes('<svg')) problems.push(`${file}: sidebar link ${href} has no icon`);
    }
    if (!hrefs.size) problems.push(`${file}: the sidebar links to no page`);
  }
}

for (const p of problems) console.error(p);
console.log(`${pages} sidebars checked, ${problems.length} problems`);
process.exit(problems.length || !pages ? 1 : 0);
