import GithubSlugger from 'github-slugger';
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { messages } from '../app/messages';
import { languages, pathIn, type Language } from '../src/languages';
import { groups, routeOf, type Entry } from '../src/nav';
import { describe, descriptionOf, dropMissingImages, escapeMdx, escapeTablePipes, headingsOf, rewriteLinks, sections, stripComments, stripTitle, titleOf, withAnchors, type Registry } from '../src/markdown';
import { docsTree } from '../src/docs-tree';
import { schemaPage } from '../src/schema-page';
import { lastModified } from '../src/lastmod';
import { isWritten, translationOf } from '../src/translations';
import { generateBrandAssets } from './brand-assets';

type Page = { title: string; description: string; text: string };

const site = join(import.meta.dir, '..');
const repo = join(site, '../..');
const [english, ...others] = languages;

const dropped = [/^Screenshots are placeholders\b/];

const read = (path: string) => readFileSync(join(repo, path), 'utf8');

function write(path: string, text: string) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, text);
}

function registryOf(language: Language): Registry {
  const registry: Registry = new Map();
  for (const group of groups) {
    for (const entry of group.entries) {
      if (entry.section) continue;
      const route = pathIn(language, routeOf(group, entry));
      registry.set(entry.source, route);
      if (language !== english) registry.set(translationOf(language, entry.source), route);
    }
  }
  return registry;
}

const registry = registryOf(english);

function anchorsOf(text: string): string[] {
  const slugger = new GithubSlugger();
  return headingsOf(text).map((name) => slugger.slug(name));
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
  const own = new Set(anchorsOf(text));
  const page = registry.get(source);
  if (!page) return text;
  return text.replace(/(?<!!)\]\(#([^)\s]+)\)/g, (all, anchor: string) => (own.has(anchor) ? all : `](${page}#${anchor})`));
}

/** The text of a repository document as MDX: without its title, its comments and missing pictures, and with links that lead to the site. */
function mdx(source: string, text: string, links: Registry): string {
  const kept = stripComments(text)
    .split(/\n{2,}/)
    .filter((block) => !dropped.some((pattern) => pattern.test(block.trim())))
    .join('\n\n');
  const pictured = dropMissingImages(kept, source, (path) => existsSync(join(repo, path)));
  return escapeMdx(rewriteLinks(escapeTablePipes(pictured), source, links)).replace(/\n{3,}/g, '\n\n');
}

function original({ source, section, kind, title, description }: Entry): Page {
  const raw = read(source);
  if (kind === 'schema') {
    const page = schemaPage(JSON.parse(raw));
    return { title: title ?? page.title, description: description ?? page.description, text: escapeMdx(page.text) };
  }
  const part = section && sections(raw, 2).get(section);
  if (section && !part) throw new Error(`${source}: no section "${section}"`);
  const text = part ? anchorsToWholePage(promoteHeadings(part.replace(/^## .+\n+/, '')), source) : stripTitle(raw);
  return { title: title ?? titleOf(raw), description: description ?? describe(raw), text: mdx(source, text, registry) };
}

function translation(language: Language, { source }: Entry, links: Registry): Page {
  const path = translationOf(language, source);
  const raw = read(path);
  const anchors = anchorsOf(read(source));
  const found = headingsOf(raw).length;
  if (found !== anchors.length) throw new Error(`${path} has ${found} headings and ${source} has ${anchors.length}`);
  const description = descriptionOf(raw);
  if (!description) throw new Error(`${path} needs a line <!-- description: ... --> under its title`);
  return { title: titleOf(raw), description, text: withAnchors(mdx(path, stripTitle(raw), links), anchors) };
}

function pageFile({ title, description, text }: Page, icon: string, source: string): string {
  if (!title || !description) throw new Error(`${source}: needs a title and a description`);
  const updated = lastModified(repo, source);
  const front = [`title: ${JSON.stringify(title)}`, `description: ${JSON.stringify(description)}`, `icon: ${JSON.stringify(icon)}`, ...(updated ? [`updated: ${JSON.stringify(updated)}`] : [])];
  return `---\n${front.join('\n')}\n---\n\n${text.trim()}\n`;
}

const metaFile = ({ icon, open, entries }: (typeof groups)[number], title: string) => `${JSON.stringify({ title, icon, defaultOpen: open ?? false, pages: entries.map(({ slug }) => slug) }, null, 2)}\n`;

const out = join(site, 'content/docs');
rmSync(out, { recursive: true, force: true });
const home = readFileSync(join(site, 'content/pages/index.mdx'), 'utf8');
write(join(out, 'index.mdx'), home);
write(join(out, 'meta.json'), `${JSON.stringify({ pages: ['index', ...groups.map(({ id }) => id)] }, null, 2)}\n`);
const titles = new Map<string, string>();
for (const group of groups) {
  write(join(out, group.id, 'meta.json'), metaFile(group, group.title));
  for (const entry of group.entries) {
    if (!existsSync(join(repo, entry.source))) throw new Error(`${entry.source} is listed in src/nav.ts but does not exist`);
    const page = original(entry);
    titles.set(routeOf(group, entry), page.title);
    write(join(out, group.id, `${entry.slug}.mdx`), pageFile(page, entry.icon, entry.source));
  }
}
write(join(site, 'content/docs-tree.json'), `${JSON.stringify(docsTree(groups, titles, home))}\n`);

const translations = join(site, 'content/translations');
rmSync(translations, { recursive: true, force: true });
const names = Object.fromEntries(
  others.map((language) => {
    const links = registryOf(language);
    const heads: Record<string, string> = messages[language.id].docs.groups;
    const first = readFileSync(join(site, `content/pages/index.${language.id}.mdx`), 'utf8');
    const said: Record<string, string> = { 'index.mdx': JSON.parse(/^title: (.+)$/m.exec(first)![1]!) };
    write(join(translations, language.id, 'index.mdx'), first);
    for (const group of groups) {
      said[group.id] = heads[group.id]!;
      write(join(translations, language.id, group.id, 'meta.json'), metaFile(group, heads[group.id]!));
      for (const entry of group.entries.filter((one) => isWritten(language, one))) {
        const page = translation(language, entry, links);
        said[`${group.id}/${entry.slug}.mdx`] = page.title;
        write(join(translations, language.id, group.id, `${entry.slug}.mdx`), pageFile(page, entry.icon, translationOf(language, entry.source)));
      }
    }
    return [language.id, said];
  }),
);
write(join(site, 'content/docs-names.json'), `${JSON.stringify(names)}\n`);

mkdirSync(join(site, 'public'), { recursive: true });
generateBrandAssets(site);
console.log(`generate: ${titles.size + 1} docs pages in content/docs, ${others.map(({ id }) => `${Object.keys(names[id]!).filter((name) => name.endsWith('.mdx')).length} of them in ${id}`).join(', ')}`);
