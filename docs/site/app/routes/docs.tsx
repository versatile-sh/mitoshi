import '../prose.css';
import '../docs.css';
import type { Route } from './+types/docs';
import { isDeepStrictEqual } from 'node:util';
import { use, useEffect } from 'react';
import { DocsLayout } from 'fumadocs-ui/layouts/notebook';
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from 'fumadocs-ui/layouts/notebook/page';
import { getBreadcrumbItems } from 'fumadocs-core/breadcrumb';
import { findNeighbour, type Item } from 'fumadocs-core/page-tree';
import { documentOf, isTranslated, sourceIn } from '@/lib/source';
import { fullTree, slimTree, type SlimNode } from '@/lib/slim-tree';
import { textOf, useText } from '@/lib/text';
import { GlyphSprite } from '@/components/glyph-sprite';
import { baseOptions } from '@/lib/layout.shared';
import { DocsHeader } from '@/components/docs-header';
import { SiteFooter } from '@/components/site-footer';
import { useMDXComponents } from '@/components/mdx';
import { seo } from '@/lib/seo';
import monoAscii from '../assets/jetbrains-mono-ascii.woff2?url';
import { preloadAllDocsPages } from '@/lib/docs-preload';
import tree from '../../content/docs-tree.json';
import names from '../../content/docs-names.json';
import { treeIn } from '../../src/docs-tree';
import { languageOf, languages, type Language } from '../../src/languages';

export const links: Route.LinksFunction = () => [{ rel: 'preload', href: monoAscii, as: 'font', type: 'font/woff2', crossOrigin: 'anonymous' }];

const [english] = languages;

const slimIn = (language: Language): SlimNode => (language === english ? (tree as SlimNode) : treeIn(tree as SlimNode, language, names[language.id as keyof typeof names]));

const pageTrees = new Map<Language, ReturnType<typeof fullTree>>();

function pageTreeIn(language: Language) {
  const known = pageTrees.get(language) ?? fullTree(slimIn(language));
  pageTrees.set(language, known);
  return known;
}

const checked = new Set<Language>();

function checkTree(language: Language) {
  if (checked.has(language)) return;
  if (!isDeepStrictEqual(slimTree(sourceIn(language).getPageTree()), slimIn(language))) throw new Error(`content/docs-tree.json is not the tree of the docs in ${language.name}; see src/docs-tree.ts`);
  checked.add(language);
}

async function pageData(params: { '*'?: string }, language: Language) {
  checkTree(language);
  const source = sourceIn(language);
  const slugs = (params['*'] ?? '').split('/').filter((v) => v.length > 0);
  const page = source.getPage(slugs);
  if (!page) throw new Response('Not found', { status: 404 });
  const crumbs = getBreadcrumbItems(page.url, source.getPageTree(), { includePage: true, includeRoot: true })
    .filter((c) => typeof c.name === 'string' && c.url)
    .map((c) => ({ name: c.name as string, path: c.url! }));
  const contents = await documentOf(language, page.path)?.load();
  const written = languages.filter((one) => one === english || isTranslated(one, page.path)).map(({ id }) => id);
  const near = findNeighbour(source.getPageTree(), page.url);
  const link = (item?: Item) => (item && typeof item.name === 'string' ? { name: item.name, url: item.url, description: typeof item.description === 'string' ? item.description : undefined } : undefined);
  return { path: page.path, written, hasContents: Boolean(contents?.toc.length), neighbours: { previous: link(near.previous), next: link(near.next) }, url: page.url, title: page.data.title, description: page.data.description ?? '', updated: page.data.updated, crumbs };
}

export function loader({ params, request }: Route.LoaderArgs) {
  return pageData(params, languageOf(new URL(request.url).pathname));
}

export async function clientLoader({ serverLoader }: Route.ClientLoaderArgs) {
  const data = await serverLoader();
  await documentOf(languageOf(data.url), data.path)?.preload();
  return data;
}

export function meta({ loaderData: data, matches }: Route.MetaArgs) {
  if (!data) return [{ title: 'Mitoshi' }];
  const text = textOf(matches);
  return seo({ path: data.url, text, written: data.written, title: `${text.docs.name} · ${data.title}`, description: data.description, crumbs: data.crumbs, doc: { updated: data.updated } });
}

type Neighbours = { previous?: { name: string; url: string; description?: string }; next?: { name: string; url: string; description?: string } };

function Content({ path, language, isOwn, neighbours }: { path: string; language: Language; isOwn: boolean; neighbours: Neighbours }) {
  const page = documentOf(language, path);
  const text = useText().docs;
  const lang = isOwn ? undefined : english.tag;
  if (!page) throw new Error(`unknown page: ${path}`);
  const { toc } = use(page.load());
  const Mdx = page.body;
  return (
    <DocsPage toc={toc} full={page.full} breadcrumb={{ enabled: false }} footer={{ items: neighbours }}>
      <DocsTitle id="main" lang={lang}>
        {page.title}
      </DocsTitle>
      <DocsDescription lang={lang}>{page.description}</DocsDescription>
      {!isOwn && <p className="as-written">{text.english}</p>}
      <DocsBody className={path === 'index.mdx' ? 'has-rows' : undefined} lang={lang}>
        <Mdx components={useMDXComponents()} />
      </DocsBody>
    </DocsPage>
  );
}

export default function Page({ loaderData }: Route.ComponentProps) {
  const base = baseOptions();
  const language = languageOf(loaderData.url);
  useEffect(() => preloadAllDocsPages(language), [language]);
  return (
    <>
      <DocsLayout {...base} nav={{ ...base.nav, mode: 'top' }} slots={{ header: DocsHeader }} tabs={false} tree={pageTreeIn(language)} containerProps={{ className: loaderData.hasContents ? undefined : 'no-contents' }}>
        <Content path={loaderData.path} language={language} isOwn={loaderData.written.includes(language.id)} neighbours={loaderData.neighbours} />
      </DocsLayout>
      <SiteFooter />
      <GlyphSprite />
    </>
  );
}
