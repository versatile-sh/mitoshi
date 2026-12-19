import { Glob } from 'bun';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dir, '../build/client');
const problems: string[] = [];
let pages = 0;

for (const file of new Glob('docs/**/index.html').scanSync(root)) {
  const html = readFileSync(join(root, file), 'utf8');
  const start = html.indexOf('id="nd-sidebar"');
  if (start < 0) {
    problems.push(`${file}: no sidebar`);
    continue;
  }
  pages++;
  const side = html.slice(start, html.indexOf('</aside>', start));
  const hrefs = new Set<string>();
  for (const [, href, inner] of side.matchAll(/<a[^>]*href="(\/docs[^"]*)"[^>]*>([\s\S]*?)<\/a>/g)) {
    if (hrefs.has(href!)) problems.push(`${file}: ${href} is linked twice in the sidebar`);
    hrefs.add(href!);
    if (!existsSync(join(root, href!, 'index.html'))) problems.push(`${file}: sidebar link ${href} leads to no page`);
    if (!inner!.includes('<svg')) problems.push(`${file}: sidebar link ${href} has no icon`);
  }
}

for (const p of problems) console.error(p);
console.log(`${pages} sidebars checked, ${problems.length} problems`);
process.exit(problems.length || !pages ? 1 : 0);
