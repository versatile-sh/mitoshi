import { copyFileSync, existsSync, globSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { readPosts, type Post } from '../src/blog';
import { docsUrls } from '../src/docs-urls';
import { llmsFull, llmsTxt, robotsTxt, sitemapXml } from '../src/find';
import { guide } from '../src/guide';
import { installScript } from '../src/install';
import { languages, missingPages, pathIn, plainPath, versionsOf } from '../src/languages';
import { lastModified } from '../src/lastmod';
import { docRoutes, groups, routeOf } from '../src/nav';
import { markdown, readPages } from '../src/pages';
import { addressOf, rawUrl, repoBlob, repoUrl, siteUrl, skillPath } from '../src/site';
import { languagesOf, messagesOf } from '../src/translations';

const out = join(import.meta.dir, '../build/client');
const content = join(import.meta.dir, '../content');
const [english, ...others] = languages;
const pages = readPages(join(content, 'docs'));
const translated = new Map(others.map((language) => [language.id as string, readPages(join(content, 'translations', language.id), language)]));
const pagesIn = ({ id }: { id: string }) => translated.get(id) ?? pages;
const everyPage = languages.flatMap(pagesIn);
const posts = readPosts(join(import.meta.dir, '..'));
if (posts.length === 0) throw new Error('content/blog has no posts');

rmSync(join(out, '__spa-fallback.html'));
for (const path of missingPages) {
  const page = join(out, path);
  renameSync(join(page, 'index.html'), `${page}.html`);
  rmSync(page, { recursive: true });
  rmSync(`${page}.data`, { force: true });
}
const drawn = globSync('**/*.html', { cwd: out });
const prerendered = drawn.filter((file) => !file.endsWith('404.html'));
if (!prerendered.includes('index.html')) throw new Error('Missing prerendered home page');
const modulePreload = /<link rel="modulepreload"[^>]*\/>/g;
const bootScript = /<script type="module" async="">([\s\S]*?)<\/script>/;
const afterLoad =
  'await new Promise((resolve) => (document.readyState === "complete" ? resolve() : addEventListener("load", () => resolve(), { once: true })));\n' +
  'await Promise.race([new Promise((resolve) => setTimeout(resolve, 1500)), new Promise((resolve) => { try { new PerformanceObserver((list, observer) => { if (list.getEntriesByName("first-contentful-paint").length) { observer.disconnect(); resolve(); } }).observe({ type: "paint", buffered: true }); } catch { resolve(); } })]);\n' +
  'await new Promise((resolve) => setTimeout(resolve, 0));\n';
const deferHydration = (html: string) =>
  html.replace(bootScript, (_, code: string) => {
    const dynamic = code
      .replace(/^import "([^"]+)";/gm, 'await import("$1");')
      .replace(/^import \* as (\w+) from "([^"]+)";/gm, 'const $1 = await import("$2");')
      .replace(/^import\("([^"]+)"\);/gm, 'await import("$1");');
    if (/^import\s/m.test(dynamic)) throw new Error('boot script keeps a static import');
    return `<script type="module">${afterLoad}${dynamic}</script>`;
  });
for (const file of drawn) {
  const path = join(out, file);
  const html = readFileSync(path, 'utf8');
  writeFileSync(path, deferHydration(html.replace(modulePreload, '')));
}
for (const url of [...docsUrls(), ...languages.flatMap((language) => ['/blog', ...posts.map((post) => post.url)].map((path) => pathIn(language, path)))]) {
  const file = `${url.slice(1)}/index.html`;
  if (!prerendered.includes(file)) throw new Error(`Missing prerendered page ${file}`);
}
for (const file of prerendered) {
  const html = readFileSync(join(out, file), 'utf8');
  const head = html.slice(0, html.indexOf('</head>'));
  if (!/<title>\s*[^<\s][^<]*<\/title>/i.test(head)) throw new Error(`${file}: missing or empty title`);
  if (!/<meta\b[^>]*\sname="description"/i.test(head)) throw new Error(`${file}: missing description`);
  if (/<meta\b(?=[^>]*\sname=["']robots["'])[^>]*\scontent=["'][^"']*\bnoindex\b/i.test(head)) throw new Error(`${file}: unexpected noindex`);
}
for (const page of everyPage) {
  const file = join(out, `${page.url}.md`);
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, markdown(page));
}

const postMarkdown = (post: Post) => {
  const text = readFileSync(join(content, 'blog', `${post.slug}.mdx`), 'utf8');
  const body = text.replace(/^---\n[\s\S]*?\n---\n?/, '').trim();
  return `# ${post.title}\n\n> ${post.description}\n\n${post.date} · ${post.author}\n\n${body}\n`;
};
for (const post of posts) writeFileSync(join(out, `${post.url}.md`), postMarkdown(post));

const byUrl = new Map(pages.map((page) => [page.url, page]));
const listed = (url: string) => {
  const page = byUrl.get(url);
  if (!page) throw new Error(`${url} has no Markdown`);
  return { title: page.title, url: `${addressOf(url)}.md`, about: page.description };
};
const sections = [
  { title: 'Docs', pages: [listed(docRoutes.home)] },
  ...groups.map((group) => ({ title: group.title, pages: group.entries.map((entry) => listed(routeOf(group, entry))) })),
  { title: 'Blog', pages: posts.map((post) => ({ title: post.title, url: `${addressOf(post.url)}.md`, about: post.description })) },
  {
    title: 'Optional',
    pages: [
      { title: 'Source code', url: repoUrl, about: 'the repository, under the MIT licence' },
      { title: 'Blog feed (RSS)', url: addressOf('/blog/rss.xml'), about: 'every post as an RSS 2.0 feed' },
      { title: 'Blog feed (Atom)', url: addressOf('/blog/feed.xml'), about: 'every post as an Atom feed' },
      { title: 'Sitemap', url: addressOf('/sitemap.xml'), about: 'every page with the day on which its text changed' },
      { title: 'Security contact', url: addressOf('/.well-known/security.txt'), about: 'how to report a vulnerability' },
    ],
  },
];
writeFileSync(join(out, 'llms.txt'), llmsTxt({ ...guide, sections }));
const texts = [...pages.map((page) => ({ url: addressOf(page.url), text: markdown(page) })), ...posts.map((post) => ({ url: addressOf(post.url), text: postMarkdown(post) }))];
writeFileSync(join(out, 'llms-full.txt'), llmsFull(texts));

const repo = join(import.meta.dir, '../../..');
const dated = languages.flatMap((language) => [
  { path: pathIn(language, '/'), updated: lastModified(repo, messagesOf(language)) },
  ...pagesIn(language).map(({ url, updated }) => ({ path: url, updated })),
  { path: pathIn(language, '/blog'), updated: posts[0]!.date },
  ...(language === english ? posts.map((post) => ({ path: post.url, updated: post.date })) : []),
]);
writeFileSync(
  join(out, 'sitemap.xml'),
  sitemapXml(dated.map(({ path, updated = '' }) => ({ url: addressOf(path), updated, languages: versionsOf(path, languagesOf(plainPath(path)).length > 1) }))),
);
writeFileSync(join(out, 'robots.txt'), robotsTxt(siteUrl));

const xml = (text: string) => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const stamp = (date: string) => new Date(date).toISOString();
writeFileSync(
  join(out, 'blog/feed.xml'),
  `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xml:lang="en">
<id>${siteUrl}/blog</id>
<title>Mitoshi blog</title>
<subtitle>Notes from the Mitoshi team.</subtitle>
<link rel="self" type="application/atom+xml" href="${siteUrl}/blog/feed.xml"/>
<link rel="alternate" type="text/html" href="${siteUrl}/blog"/>
<updated>${stamp(posts[0]!.date)}</updated>
${posts
  .map(
    (p) => `<entry>
<id>${siteUrl}${p.url}</id>
<title>${xml(p.title)}</title>
<link rel="alternate" type="text/html" href="${siteUrl}${p.url}"/>
<published>${stamp(p.date)}</published>
<updated>${stamp(p.date)}</updated>
<author><name>${xml(p.author)}</name></author>
<summary>${xml(p.description)}</summary>
</entry>`,
  )
  .join('\n')}
</feed>
`,
);

const rfc822 = (date: string) => new Date(date).toUTCString();
writeFileSync(
  join(out, 'blog/rss.xml'),
  `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/elements/1.1/">
<channel>
<title>Mitoshi blog</title>
<link>${siteUrl}/blog</link>
<description>Notes from the Mitoshi team on CI observability, governance and audit, and using Mitoshi from a coding agent.</description>
<language>en</language>
<lastBuildDate>${rfc822(posts[0]!.date)}</lastBuildDate>
<atom:link href="${siteUrl}/blog/rss.xml" rel="self" type="application/rss+xml"/>
${posts
  .map(
    (p) => `<item>
<title>${xml(p.title)}</title>
<link>${siteUrl}${p.url}</link>
<guid isPermaLink="true">${siteUrl}${p.url}</guid>
<pubDate>${rfc822(p.date)}</pubDate>
<dc:creator>${xml(p.author)}</dc:creator>
<description>${xml(p.description)}</description>
</item>`,
  )
  .join('\n')}
</channel>
</rss>
`,
);

const expires = new Date(Date.now() + 180 * 24 * 3600 * 1000).toISOString();
mkdirSync(join(out, '.well-known'), { recursive: true });
writeFileSync(
  join(out, '.well-known/security.txt'),
  `Contact: ${repoUrl}/security/advisories/new\nExpires: ${expires}\nPreferred-Languages: en, pt\nPolicy: ${repoBlob}SECURITY.md\nCanonical: ${siteUrl}/.well-known/security.txt\n`,
);

let installed = false;
if (existsSync(installScript)) {
  copyFileSync(installScript, join(out, 'install'));
  installed = true;
} else {
  console.warn(`postbuild: ${installScript} does not exist; /install is not served`);
}
if (!existsSync(join(import.meta.dir, '../../../', skillPath))) console.warn(`postbuild: ${rawUrl}${skillPath} has no source in this checkout`);
console.log(`postbuild: ${everyPage.length} Markdown pages, llms.txt, llms-full.txt, sitemap.xml (${dated.length} addresses), robots.txt, blog/rss.xml, blog/feed.xml, ${posts.length} post .md, security.txt, 404.html${installed ? ', install' : ''}`);
