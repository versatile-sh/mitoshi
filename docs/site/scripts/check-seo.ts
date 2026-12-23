import { existsSync, globSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { aiCrawlers } from '../src/crawlers';
import { languageOf, languages, pathIn, plainPath, searchFile, suffixOf } from '../src/languages';
import { handle } from '../src/main';
import { groupRedirects } from '../src/nav';
import { siteUrl } from '../src/site';
import { languagesOf } from '../src/translations';

const out = join(import.meta.dir, '../build/client');
const problems: string[] = [];
const fail = (where: string, what: string) => problems.push(`${where}: ${what}`);

const attr = (tag: string, name: string) => new RegExp(`\\s${name}="([^"]*)"`).exec(tag)?.[1];
const decode = (text: string) => text.replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&#x27;|&#39;/g, "'");
const metas = (head: string) => head.match(/<meta\b[^>]*>/g) ?? [];
const links = (head: string) => head.match(/<link\b[^>]*>/g) ?? [];
const metaContent = (head: string, key: 'name' | 'property', value: string) => {
  const tag = metas(head).find((m) => attr(m, key) === value);
  return tag === undefined ? undefined : decode(attr(tag, 'content') ?? '');
};

const files = globSync('**/*.html', { cwd: out }).filter((f) => !f.endsWith('404.html')).sort();
const routeOf = (file: string) => (file === 'index.html' ? '' : `/${file.replace(/\/index\.html$/, '')}`);
const address = (path: string) => `${siteUrl}${path === '/' ? '' : path}`;
const isOwn = (file: string) => languagesOf(plainPath(routeOf(file) || '/')).includes(languageOf(routeOf(file) || '/'));
const titles = new Map<string, string>();
const descriptions = new Map<string, string>();

const requiredTypes = (route: string): string[] => {
  if (route === '/') return ['Organization', 'WebSite', 'SoftwareApplication', 'FAQPage'];
  if (route === '/docs' || route.startsWith('/docs/')) return ['Organization', 'TechArticle', 'BreadcrumbList'];
  if (route === '/blog') return ['Organization', 'Blog', 'BreadcrumbList'];
  if (route.startsWith('/blog/')) return ['Organization', 'BlogPosting', 'BreadcrumbList'];
  return ['Organization'];
};
const typesOf = (node: Record<string, unknown>): string[] => [node['@type']].flat().filter((t): t is string => typeof t === 'string');

for (const file of files) {
  const route = routeOf(file);
  const where = route || '/';
  const html = readFileSync(join(out, file), 'utf8');
  const head = html.slice(0, html.indexOf('</head>'));
  const page = plainPath(where);
  const language = languageOf(where);
  const written = languagesOf(page);
  const own = isOwn(file) ? language : languages[0];
  const url = address(pathIn(own, where));
  const isArticle = page.startsWith('/docs') || page.startsWith('/blog/');

  if (!html.trimStart().slice(0, 60).toLowerCase().startsWith(`<!doctype html><html lang="${language.tag.toLowerCase()}"`)) fail(where, `html lang is not "${language.tag}"`);
  const title = decode(/<title>([^<]*)<\/title>/.exec(head)?.[1]?.trim() ?? '');
  if (!title) fail(where, 'missing title');
  else if (titles.has(title)) fail(where, `duplicate title with ${titles.get(title)}: ${title}`);
  else titles.set(title, where);
  const description = metaContent(head, 'name', 'description') ?? '';
  if (!description) fail(where, 'missing description');
  else if (description.length > 160) fail(where, `description is ${description.length} characters, the limit is 160`);
  else if (isOwn(file) && descriptions.has(description)) fail(where, `duplicate description with ${descriptions.get(description)}`);
  else if (isOwn(file)) descriptions.set(description, where);

  const canonical = links(head).filter((l) => attr(l, 'rel') === 'canonical');
  if (canonical.length !== 1) fail(where, `${canonical.length} canonical links`);
  else if (attr(canonical[0]!, 'href') !== url) fail(where, `canonical ${attr(canonical[0]!, 'href')} is not ${url}`);

  const spoken = Object.fromEntries(links(head).filter((l) => attr(l, 'hrefLang') ?? attr(l, 'hreflang')).map((l) => [attr(l, 'hrefLang') ?? attr(l, 'hreflang'), attr(l, 'href')]));
  const wanted = written.length > 1 ? { ...Object.fromEntries(written.map((l) => [l.tag, address(pathIn(l, where))])), 'x-default': address(page) } : {};
  if (!Bun.deepEquals(spoken, wanted)) fail(where, `the links to its languages are ${JSON.stringify(spoken)}, not ${JSON.stringify(wanted)}`);

  const og = (property: string) => metaContent(head, 'property', property);
  if (og('og:locale') !== own.locale) fail(where, `og:locale ${og('og:locale')} is not ${own.locale}`);
  for (const property of ['og:title', 'og:description', 'og:url', 'og:image', 'og:type', 'og:site_name']) if (!og(property)) fail(where, `missing ${property}`);
  if (og('og:url') !== url) fail(where, `og:url ${og('og:url')} is not ${url}`);
  if (og('og:type') !== (isArticle ? 'article' : 'website')) fail(where, `og:type ${og('og:type')}`);
  if (og('og:image:width') !== '1200') fail(where, 'og:image:width is not 1200');
  if (og('og:image:height') !== '630') fail(where, 'og:image:height is not 630');
  const section = page === '/docs' || page.startsWith('/docs/') ? 'docs' : page === '/blog' || page.startsWith('/blog/') ? 'blog' : 'home';
  const card = `og-${section}${suffixOf(language)}.png`;
  const socialImage = `${siteUrl}/${card}`;
  if (!existsSync(join(out, card))) fail(where, `its share card ${card} does not exist`);
  if (og('og:image') !== socialImage) fail(where, `og:image does not use the ${section} card`);
  if (metaContent(head, 'name', 'twitter:image') !== socialImage) fail(where, `twitter:image does not use the ${section} card`);
  if (metaContent(head, 'name', 'twitter:card') !== 'summary_large_image') fail(where, 'twitter:card is not summary_large_image');
  if (metaContent(head, 'name', 'twitter:image') === undefined) fail(where, 'missing twitter:image');
  if (metaContent(head, 'name', 'robots')?.includes('noindex')) fail(where, 'noindex on an indexable page');

  const headings = [...html.matchAll(/<h([1-6])[\s>]/g)].map((m) => Number(m[1]));
  if (headings.filter((h) => h === 1).length !== 1) fail(where, `${headings.filter((h) => h === 1).length} h1 elements`);
  if (headings[0] !== 1) fail(where, `the first heading is h${headings[0]}`);
  headings.forEach((h, i) => {
    if (i > 0 && h > headings[i - 1]! + 1) fail(where, `heading order jumps from h${headings[i - 1]} to h${h}`);
  });

  if (section === 'docs') {
    const alternate = links(head).find((l) => attr(l, 'rel') === 'alternate' && attr(l, 'type') === 'text/markdown');
    if (attr(alternate ?? '', 'href') !== `${url}.md`) fail(where, 'missing markdown alternate link');
  }

  const blocks = [...head.matchAll(/<script type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/g)];
  if (blocks.length !== 1) fail(where, `${blocks.length} JSON-LD blocks, expected 1`);
  for (const block of blocks) {
    try {
      const data = JSON.parse(block[1]!) as { '@context'?: string; '@graph'?: Record<string, unknown>[] };
      if (data['@context'] !== 'https://schema.org') fail(where, 'JSON-LD @context is not https://schema.org');
      const types = (data['@graph'] ?? []).flatMap(typesOf);
      for (const type of requiredTypes(page)) if (!types.includes(type)) fail(where, `JSON-LD lacks ${type}`);
    } catch {
      fail(where, 'JSON-LD does not parse');
    }
  }
}

for (const name of ['favicon.svg', 'favicon.ico', 'favicon-16.png', 'favicon-32.png', 'favicon-48.png', 'favicon-192.png', 'favicon-512.png', 'apple-touch-icon.png', 'og-home.png', 'og-docs.png', 'og-blog.png']) {
  if (!existsSync(join(out, name))) fail(name, 'missing generated brand asset');
}

for (const language of languages) {
  for (const place of ['/nowhere', '/docs/nowhere', '/blog/nowhere', '/blog/2026/nowhere']) {
    const url = address(pathIn(language, place));
    const answer = await handle(new Request(url));
    const html = await answer.text();
    if (answer.status !== 404) fail(url, `answers ${answer.status} for a page that does not exist`);
    if (!html.includes(`<html lang="${language.tag}"`)) fail(url, `does not say in ${language.name} that the page is missing`);
    if (!html.includes('<meta name="robots" content="noindex"/>')) fail(url, 'is not noindex');
  }
}

const read = (name: string) => readFileSync(join(out, name), 'utf8');
const status = async (url: string) => {
  const res = await handle(new Request(url));
  await res.body?.cancel();
  return res;
};

const sitemap = read('sitemap.xml');
const entries = [...sitemap.matchAll(/<url><loc>([^<]+)<\/loc>(?:<lastmod>([^<]+)<\/lastmod>)?(?:<xhtml:link [^>]*>)*<\/url>/g)].map((m) => ({ loc: m[1]!, lastmod: m[2] }));
const listed = new Set(entries.map((e) => e.loc));
if (entries.length === 0) fail('sitemap.xml', 'has no URLs');
if (listed.size !== entries.length) fail('sitemap.xml', 'lists a URL twice');
for (const e of entries) {
  if (e.lastmod !== undefined && Number.isNaN(Date.parse(e.lastmod))) fail('sitemap.xml', `${e.loc} has an invalid lastmod`);
  const res = await status(e.loc);
  if (res.status !== 200) fail('sitemap.xml', `${e.loc} answers ${res.status}`);
  if (Object.keys(groupRedirects).some((g) => e.loc === `${siteUrl}${g}`)) fail('sitemap.xml', `${e.loc} is a redirect`);
}
for (const file of files) if (listed.has(`${siteUrl}${routeOf(file)}`) !== isOwn(file)) fail('sitemap.xml', `${isOwn(file) ? 'misses' : 'lists, although it is written in English only,'} ${routeOf(file) || '/'}`);
if (entries.some((e) => e.lastmod === undefined && e.loc.includes('/blog'))) fail('sitemap.xml', 'a blog URL has no lastmod');

const robots = read('robots.txt');
if (!robots.includes(`Sitemap: ${siteUrl}/sitemap.xml`)) fail('robots.txt', 'has no Sitemap line');
if (/^Disallow:\s*\S/m.test(robots)) fail('robots.txt', 'disallows a path');
for (const bot of aiCrawlers) if (!new RegExp(`User-agent: ${bot}\\nAllow: /\\n`).test(robots)) fail('robots.txt', `does not allow ${bot}`);

const llms = read('llms.txt');
const llmsLines = llms.split('\n');
if (!llmsLines[0]!.startsWith('# ')) fail('llms.txt', 'does not start with an H1');
if (!llmsLines.some((l) => l.startsWith('> '))) fail('llms.txt', 'has no summary blockquote');
if (!/^## Optional$/m.test(llms)) fail('llms.txt', 'has no Optional section');
const llmsLinks = [...llms.matchAll(/^- \[[^\]]+\]\((https:\/\/mitoshi\.versatile\.sh[^)]+)\): \S/gm)].map((m) => m[1]!);
for (const line of llmsLines.filter((l) => /^- \[/.test(l))) if (!/^- \[[^\]]+\]\([^)]+\): \S/.test(line)) fail('llms.txt', `link without a description: ${line}`);
for (const link of llmsLinks) {
  const res = await status(link);
  if (res.status !== 200) fail('llms.txt', `${link} answers ${res.status}`);
}
for (const file of files.filter((f) => f.startsWith('docs'))) {
  const md = `${routeOf(file)}.md`;
  if (!llms.includes(`${siteUrl}${md}`) && !read('llms-full.txt').includes(`Source: ${siteUrl}${routeOf(file)}\n`)) fail('llms.txt', `does not reach ${md}`);
}
if (read('llms-full.txt').length < 1000) fail('llms-full.txt', 'is empty');

const rss = read('blog/rss.xml');
const posts = files.filter((f) => f.startsWith('blog/') && f !== 'blog/index.html');
if (!/^<\?xml[^>]*\?>\s*<rss version="2\.0"/.test(rss)) fail('blog/rss.xml', 'is not RSS 2.0');
if ((rss.match(/<item>/g) ?? []).length !== posts.length) fail('blog/rss.xml', 'does not list every post');
for (const file of posts) if (!rss.includes(`<guid isPermaLink="true">${siteUrl}${routeOf(file)}</guid>`)) fail('blog/rss.xml', `misses ${routeOf(file)}`);
if (!read('blog/feed.xml').includes('<feed')) fail('blog/feed.xml', 'is not an Atom feed');

const types: [string, string][] = [
  ['/robots.txt', 'text/plain'],
  ['/llms.txt', 'text/plain'],
  ['/llms-full.txt', 'text/plain'],
  ['/sitemap.xml', 'application/xml'],
  ['/blog/rss.xml', 'application/rss+xml'],
  ['/blog/feed.xml', 'application/atom+xml'],
  ['/docs/start/faq.md', 'text/markdown'],
  ['/pt-br/docs/start/faq.md', 'text/markdown'],
  ...languages.map((language): [string, string] => [searchFile(language), 'application/json']),
  ['/.well-known/security.txt', 'text/plain'],
];
for (const [path, type] of types) {
  const res = await status(`${siteUrl}${path}`);
  if (res.status !== 200) fail(path, `answers ${res.status}`);
  else if (!(res.headers.get('content-type') ?? '').startsWith(type)) fail(path, `content-type is ${res.headers.get('content-type')}, expected ${type}`);
}

if (problems.length > 0) {
  console.error(problems.join('\n'));
  throw new Error(`seo: ${problems.length} problem(s)`);
}
console.log(`seo: ${files.length} pages in ${languages.length} languages, ${entries.length} sitemap URLs, ${llmsLinks.length} llms.txt links, 0 problems`);
