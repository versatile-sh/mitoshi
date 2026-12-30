import '../text.css';
import '../docs.css';
import type { Route } from './+types/docs';
import { isDeepStrictEqual } from 'node:util';
import { use, useEffect } from 'react';
import { Link } from 'react-router';
import { DocsLayout } from 'fumadocs-ui/layouts/notebook';
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from 'fumadocs-ui/layouts/notebook/page';
import { findNeighbour, type Item } from 'fumadocs-core/page-tree';
import { documentOf, isTranslated, sourceIn } from '@/lib/source';
import { fullTree, slimTree, type SlimNode } from '@/lib/slim-tree';
import { textOf, useText } from '@/lib/text';
import { GlyphSprite } from '@/components/glyph-sprite';
import { docsOptions } from '@/lib/layout.shared';
import { clayOf } from '@/lib/doc-clay';
import { Clay } from '@/kit';
import { DocsHeader } from '@/components/docs-header';
import { SiteFooter } from '@/components/site-footer';
import { useMDXComponents } from '@/components/mdx';
import { AsWritten } from '@/components/ui';
import { seo } from '@/lib/seo';
import { appName, docsRoute } from '@/lib/shared';
import { preloadAllDocsPages } from '@/lib/docs-preload';
import tree from '../../content/docs-tree.json';
import names from '../../content/docs-names.json';
import { treeIn } from '../../src/docs-tree';
import { dayIn, languageOf, languages, pathIn, plainPath, type Language } from '../../src/languages';
import NotFound from './not-found';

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
  if (!page) return null;
  const contents = await documentOf(language, page.path)?.load();
  const written = languages.filter((one) => one === english || isTranslated(one, page.path)).map(({ id }) => id);
  const near = findNeighbour(source.getPageTree(), page.url);
  const link = (item?: Item) => (item && typeof item.name === 'string' ? { name: item.name, url: item.url, description: typeof item.description === 'string' ? item.description : undefined } : undefined);
  return { path: page.path, written, hasContents: Boolean(contents?.toc.length), neighbours: { previous: link(near.previous), next: link(near.next) }, url: page.url, title: page.data.title, seoTitle: page.data.seoTitle, description: page.data.description ?? '', updated: page.data.updated };
}

export function loader({ params, request }: Route.LoaderArgs) {
  return pageData(params, languageOf(new URL(request.url).pathname));
}

export async function clientLoader({ serverLoader }: Route.ClientLoaderArgs) {
  const data = await serverLoader();
  if (data) await documentOf(languageOf(data.url), data.path)?.preload();
  return data;
}

export function meta({ loaderData: data, matches }: Route.MetaArgs) {
  if (!data) return [];
  const text = textOf(matches);
  const { url, title, updated } = data;
  const docs = { name: text.header.docs, path: docsRoute };
  return seo({
    path: url,
    text,
    written: data.written,
    title: data.seoTitle ?? `${title} · ${appName}`,
    description: data.description,
    article: { headline: title, updated },
    steps: plainPath(url) === docsRoute ? [docs] : [docs, { name: title, path: url }],
  });
}

type Found = NonNullable<Awaited<ReturnType<typeof pageData>>>;

function Content({ path, url, language, isOwn, neighbours }: { path: string; url: string; language: Language; isOwn: boolean; neighbours: Found['neighbours'] }) {
  const page = documentOf(language, path);
  const text = useText().docs;
  const lang = isOwn ? undefined : english.tag;
  if (!page) throw new Error(`unknown page: ${path}`);
  const { toc } = use(page.load());
  const Mdx = page.body;
  const piece = clayOf(plainPath(url));
  return (
    <DocsPage toc={toc} full={page.full} breadcrumb={{ enabled: false }} footer={{ items: neighbours }}>
      {piece ? <Clay className="k-doc-clay" piece={piece} first /> : null}
      <DocsTitle id="main" lang={lang}>
        {page.title}
      </DocsTitle>
      <DocsDescription lang={lang}>{page.description}</DocsDescription>
      {!isOwn && <AsWritten>{text.english}</AsWritten>}
      {page.newer && (
        <AsWritten>
          <Link to={pathIn(english, url)} hrefLang={english.tag}>
            {text.newer(dayIn(language, page.newer))}
          </Link>
        </AsWritten>
      )}
      <DocsBody lang={lang}>
        <Mdx components={useMDXComponents()} />
      </DocsBody>
    </DocsPage>
  );
}

function Document({ page }: { page: Found }) {
  const language = languageOf(page.url);
  useEffect(
    function fetchTheOtherPagesWhenIdle() {
      return preloadAllDocsPages(language);
    },
    [language],
  );
  return (
    <>
      <DocsLayout {...docsOptions()} slots={{ header: DocsHeader }} tabs={false} tree={pageTreeIn(language)} containerProps={{ className: page.hasContents ? undefined : 'no-contents' }}>
        <Content path={page.path} url={page.url} language={language} isOwn={page.written.includes(language.id)} neighbours={page.neighbours} />
      </DocsLayout>
      <SiteFooter />
      <GlyphSprite />
    </>
  );
}

export default function Page({ loaderData: page }: Route.ComponentProps) {
  return page ? <Document page={page} /> : <NotFound />;
}
