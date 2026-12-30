import GithubSlugger from 'github-slugger';
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { messages } from '../app/messages';
import { member } from '../src/family';
import { languages, pathIn, type Language } from '../src/languages';
import { groups, routeOf, type Entry } from '../src/nav';
import { counterpart, describe, descriptionOf, dropMissingImages, escapeMdx, escapeTablePipes, headingsOf, nameLinks, rewriteLinks, sections, stripComments, stripTitle, titleOf, withAnchors, type Registry } from '../src/markdown';
import { docsTree } from '../src/docs-tree';
import { schemaPage } from '../src/schema-page';
import { lastModified, newerOriginal } from '../src/lastmod';
import { firstPageOf, isWritten, lineOf, translationOf } from '../src/translations';
import { generateBrandAssets } from './brand-assets';

type Page = { title: string; seoTitle?: string; description: string; text: string };
type Shelf = { routes: Registry; titles: Map<string, string> };

const site = join(import.meta.dir, '..');
const repo = join(site, '../..');
const [english, ...others] = languages;

const files: Record<string, string> = {
  'docs/config.schema.json': 'The file is `mitoshi.yaml` or `mitoshi.json` at the repository root, or the file given to `--config`.',
  'docs/extension.schema.json': 'The file is `extension.yaml` in the folder of the extension.',
};
const dropped = [/^Screenshots are placeholders\b/];

const read = (path: string) => readFileSync(join(repo, path), 'utf8');

const dates = new Map<string, string | undefined>();

function dateOf(source: string): string | undefined {
  if (!dates.has(source)) dates.set(source, lastModified(repo, source));
  return dates.get(source);
}

/** The latest day on which one of the places that hold the words of a page changed. */
function dayOf(sources: readonly string[]): string {
  const days = sources.map((source) => {
    const day = dateOf(source);
    if (!day) throw new Error(`${source} has no date in content-dates.json; run "bun run dates"`);
    return day;
  });
  return days.sort().at(-1)!;
}

function write(path: string, text: string) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, text);
}

function shelfOf(language: Language): Shelf {
  const shelf: Shelf = { routes: new Map(), titles: new Map() };
  for (const group of groups) {
    for (const entry of group.entries) {
      if (entry.section) continue;
      const own = translationOf(language, entry.source);
      const translated = language !== english && isWritten(language, entry);
      const title = translated ? titleOf(read(own)) : (entry.title ?? titleOf(read(entry.source)));
      for (const path of language === english ? [entry.source] : [entry.source, own]) {
        shelf.routes.set(path, pathIn(language, routeOf(group, entry)));
        shelf.titles.set(path, title);
      }
    }
  }
  return shelf;
}

const shelf = shelfOf(english);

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

const withoutHeading = (part: string) => promoteHeadings(part.replace(/^## .+\n+/, ''));

/** A part of a document as a page of its own: a link to a place that is not in the part leads to the whole page. */
function partPage(part: string, anchors: readonly string[], page: string | undefined): string {
  const text = withoutHeading(part);
  if (!page) return text;
  const own = new Set(anchors);
  return text.replace(/(?<!!)\]\(#([^)\s]+)\)/g, (all, anchor: string) => (own.has(anchor) ? all : `](${page}#${anchor})`));
}

/** The text of a repository document as MDX: without its title, its comments and missing pictures, and with links that lead to the site and carry the names of its pages. */
function mdx(source: string, text: string, { routes, titles }: Shelf): string {
  const kept = stripComments(text)
    .split(/\n{2,}/)
    .filter((block) => !dropped.some((pattern) => pattern.test(block.trim())))
    .join('\n\n');
  const pictured = dropMissingImages(kept, source, (path) => existsSync(join(repo, path)));
  return escapeMdx(rewriteLinks(nameLinks(escapeTablePipes(pictured), source, titles), source, routes)).replace(/\n{3,}/g, '\n\n');
}

function original({ source, section, kind, title, seoTitle, description: said }: Entry): Page {
  const raw = read(source);
  const description = said?.replace('{sentence}', member('mitoshi').sentence.en);
  if (kind === 'schema') {
    const page = schemaPage(JSON.parse(raw), files[source]!);
    return { title: title ?? page.title, seoTitle, description: description ?? page.description, text: escapeMdx(page.text) };
  }
  const part = section && sections(raw, 2).get(section);
  if (section && !part) throw new Error(`${source}: no section "${section}"`);
  const text = part ? partPage(part, anchorsOf(withoutHeading(part)), shelf.routes.get(source)) : stripTitle(raw);
  return { title: title ?? titleOf(raw), seoTitle, description: description ?? describe(raw), text: mdx(source, text, shelf) };
}

function translation(language: Language, { source, section }: Entry, own: Shelf): Page {
  const path = translationOf(language, source);
  const raw = read(path);
  const from = read(source);
  const [total, found] = [headingsOf(from).length, headingsOf(raw).length];
  if (found !== total) throw new Error(`${path} has ${found} headings and ${source} has ${total}`);
  const part = section && counterpart(from, raw, 2, section);
  const anchors = anchorsOf(section ? withoutHeading(sections(from, 2).get(section)!) : from);
  const text = part ? partPage(part, anchors, own.routes.get(source)) : stripTitle(raw);
  const title = part ? /^## (.+)/.exec(part)![1]! : titleOf(raw);
  const description = descriptionOf(part || raw);
  if (!description) throw new Error(`${path} needs a line <!-- description: ... --> under "${title}"`);
  return { title, description, text: withAnchors(mdx(path, text, own), anchors) };
}

function pageFile({ title, seoTitle, description, text }: Page, icon: string, sources: readonly [string, ...string[]]): string {
  const [source] = sources;
  if (!title || !description) throw new Error(`${source}: needs a title and a description`);
  const front = { title, seoTitle, description, icon, updated: dayOf(sources), newer: newerOriginal(dateOf, source) };
  const lines = Object.entries(front).flatMap(([name, value]) => (value ? [`${name}: ${JSON.stringify(value)}`] : []));
  return `---\n${lines.join('\n')}\n---\n\n${text.trim()}\n`;
}

/** The first page of the docs in one language, which the site writes itself, with the day of its words. */
const firstPage = (language: Language) => read(firstPageOf(language)).replace('\n---\n', `\nupdated: ${JSON.stringify(dayOf([firstPageOf(language)]))}\n---\n`);

const metaFile = ({ icon, open, entries }: (typeof groups)[number], title: string) => `${JSON.stringify({ title, icon, defaultOpen: open ?? false, pages: entries.map(({ slug }) => slug) }, null, 2)}\n`;

const out = join(site, 'content/docs');
rmSync(out, { recursive: true, force: true });
const home = firstPage(english);
write(join(out, 'index.mdx'), home);
write(join(out, 'meta.json'), `${JSON.stringify({ pages: ['index', ...groups.map(({ id }) => id)] }, null, 2)}\n`);
const titles = new Map<string, string>();
for (const group of groups) {
  write(join(out, group.id, 'meta.json'), metaFile(group, group.title));
  for (const entry of group.entries) {
    if (!existsSync(join(repo, entry.source))) throw new Error(`${entry.source} is listed in src/nav.ts but does not exist`);
    const page = original(entry);
    titles.set(routeOf(group, entry), page.title);
    write(join(out, group.id, `${entry.slug}.mdx`), pageFile(page, entry.icon, [entry.source, lineOf(entry)]));
  }
}
write(join(site, 'content/docs-tree.json'), `${JSON.stringify(docsTree(groups, titles, home))}\n`);

const translations = join(site, 'content/translations');
rmSync(translations, { recursive: true, force: true });
const names = Object.fromEntries(
  others.map((language) => {
    const own = shelfOf(language);
    const heads: Record<string, string> = messages[language.id].docs.groups;
    const first = firstPage(language);
    const said: Record<string, string> = { 'index.mdx': JSON.parse(/^title: (.+)$/m.exec(first)![1]!) };
    write(join(translations, language.id, 'index.mdx'), first);
    for (const group of groups) {
      said[group.id] = heads[group.id]!;
      write(join(translations, language.id, group.id, 'meta.json'), metaFile(group, heads[group.id]!));
      for (const entry of group.entries.filter((one) => isWritten(language, one))) {
        const page = translation(language, entry, own);
        said[`${group.id}/${entry.slug}.mdx`] = page.title;
        write(join(translations, language.id, group.id, `${entry.slug}.mdx`), pageFile(page, entry.icon, [translationOf(language, entry.source)]));
      }
    }
    return [language.id, said];
  }),
);
write(join(site, 'content/docs-names.json'), `${JSON.stringify(names)}\n`);

mkdirSync(join(site, 'public'), { recursive: true });
generateBrandAssets(site);
console.log(`generate: ${titles.size + 1} docs pages in content/docs, ${others.map(({ id }) => `${Object.keys(names[id]!).filter((name) => name.endsWith('.mdx')).length} of them in ${id}`).join(', ')}`);
