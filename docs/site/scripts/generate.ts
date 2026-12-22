import GithubSlugger from 'github-slugger';
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { groups, routeOf } from '../src/nav';
import { describe, dropMissingImages, escapeMdx, escapeTablePipes, rewriteLinks, sections, stripComments, stripTitle, titleOf, type Registry } from '../src/markdown';
import { docsTree } from '../src/docs-tree';
import { schemaPage } from '../src/schema-page';
import { lastModified } from '../src/lastmod';
import { generateBrandAssets } from './brand-assets';

const site = join(import.meta.dir, '..');
const repo = join(site, '../..');
const out = join(site, 'content/docs');

const dropped = [/^Screenshots are placeholders\b/];

const registry: Registry = new Map();
const slugger = new GithubSlugger();
for (const group of groups) for (const entry of group.entries) if (!entry.section) registry.set(entry.source, routeOf(group, entry));

function front(title: string, description: string, icon: string, updated?: string): string {
  const date = updated ? `updated: ${JSON.stringify(updated)}\n` : '';
  return `---\ntitle: ${JSON.stringify(title)}\ndescription: ${JSON.stringify(description)}\nicon: ${JSON.stringify(icon)}\n${date}---\n\n`;
}

function promoteHeadings(text: string): string {
  let fenced = false;
  return text
    .split('\n')
    .map((line) => {
      if (/^(```|~~~)/.test(line)) fenced = !fenced;
      return !fenced && /^#{3,6} /.test(line) ? line.slice(1) : line;
    })
    .join('\n');
}

function anchorsToWholePage(text: string, source: string): string {
  const own = new Set([...text.matchAll(/^#{2,6} (.+)$/gm)].map((m) => slugger.slug(m[1]!)));
  slugger.reset();
  const page = registry.get(source);
  if (!page) return text;
  return text.replace(/(?<!!)\]\(#([^)\s]+)\)/g, (all, anchor: string) => (own.has(anchor) ? all : `](${page}#${anchor})`));
}

function body(source: string, raw: string, section?: string): { title: string; text: string } {
  const title = titleOf(raw);
  let text = raw;
  if (section) text = sections(raw, 2).get(section) ?? '';
  if (section && !text) throw new Error(`${source}: no section "${section}"`);
  text = section ? text.replace(/^## .+\n+/, '') : stripTitle(text);
  if (section) text = promoteHeadings(text);
  text = stripComments(text);
  text = text
    .split(/\n{2,}/)
    .filter((block) => !dropped.some((pattern) => pattern.test(block.trim())))
    .join('\n\n');
  text = dropMissingImages(text, source, (path) => existsSync(join(repo, path)));
  if (section) text = anchorsToWholePage(text, source);
  return { title, text: escapeMdx(rewriteLinks(escapeTablePipes(text), source, registry)).replace(/\n{3,}/g, '\n\n') };
}

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });

const index = readFileSync(join(site, 'content/pages/index.mdx'), 'utf8');
writeFileSync(join(out, 'index.mdx'), index);
writeFileSync(join(out, 'meta.json'), `${JSON.stringify({ pages: ['index', ...groups.map((g) => g.id)] }, null, 2)}\n`);

const titles = new Map<string, string>();

let pages = 1;
for (const group of groups) {
  const dir = join(out, group.id);
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, 'meta.json'), `${JSON.stringify({ title: group.title, icon: group.icon, defaultOpen: group.open ?? false, pages: group.entries.map((e) => e.slug) }, null, 2)}\n`);
  for (const entry of group.entries) {
    const path = join(repo, entry.source);
    if (!existsSync(path)) throw new Error(`${entry.source} is listed in src/nav.ts but does not exist`);
    const raw = readFileSync(path, 'utf8');
    let title: string;
    let text: string;
    let description: string;
    if (entry.kind === 'schema') {
      const page = schemaPage(JSON.parse(raw));
      title = entry.title ?? page.title;
      text = escapeMdx(page.text);
      description = entry.description ?? page.description;
    } else {
      const made = body(entry.source, raw, entry.section);
      title = entry.title ?? made.title;
      text = made.text;
      description = entry.description ?? describe(raw);
    }
    if (!title || !description) throw new Error(`${entry.source}: needs a title and a description`);
    titles.set(routeOf(group, entry), title);
    writeFileSync(join(dir, `${entry.slug}.mdx`), `${front(title, description, entry.icon, lastModified(repo, entry.source))}${text.trim()}\n`);
    pages++;
  }
}
writeFileSync(join(site, 'content/docs-tree.json'), `${JSON.stringify(docsTree(groups, titles, index))}\n`);
mkdirSync(join(site, 'public'), { recursive: true });
generateBrandAssets(site);
console.log(`generate: ${pages} docs pages in content/docs`);
