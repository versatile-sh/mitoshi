import '../prose.css';
import '../docs.css';
import type { Route } from './+types/docs';
import { isDeepStrictEqual } from 'node:util';
import { use, useEffect } from 'react';
import { DocsLayout } from 'fumadocs-ui/layouts/notebook';
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from 'fumadocs-ui/layouts/notebook/page';
import { getBreadcrumbItems } from 'fumadocs-core/breadcrumb';
import { findNeighbour, type Item } from 'fumadocs-core/page-tree';
import { docs, source } from '@/lib/source';
import { fullTree, slimTree, type SlimNode } from '@/lib/slim-tree';
import { GlyphSprite } from '@/components/glyph-sprite';
import { baseOptions } from '@/lib/layout.shared';
import { DocsHeader } from '@/components/docs-header';
import { SiteFooter } from '@/components/site-footer';
import { useMDXComponents } from '@/components/mdx';
import { seo } from '@/lib/seo';
import monoAscii from '../assets/jetbrains-mono-ascii.woff2?url';
import { preloadAllDocsPages } from '@/lib/docs-preload';
import tree from '../../content/docs-tree.json';

export const links: Route.LinksFunction = () => [{ rel: 'preload', href: monoAscii, as: 'font', type: 'font/woff2', crossOrigin: 'anonymous' }];

const pageTree = fullTree(tree as SlimNode);

let sameTree = false;

function checkTree() {
  sameTree ||= isDeepStrictEqual(slimTree(source.getPageTree()), tree);
  if (!sameTree) throw new Error('content/docs-tree.json is not the tree of the docs; see src/docs-tree.ts');
}

async function pageData(params: { '*'?: string }) {
  checkTree();
  const slugs = (params['*'] ?? '').split('/').filter((v) => v.length > 0);
  const page = source.getPage(slugs);
  if (!page) throw new Response('Not found', { status: 404 });
  const crumbs = getBreadcrumbItems(page.url, source.getPageTree(), { includePage: true, includeRoot: true })
    .filter((c) => typeof c.name === 'string' && c.url)
    .map((c) => ({ name: c.name as string, path: c.url! }));
  const contents = await docs.getPage(page.path)?.load();
  const near = findNeighbour(source.getPageTree(), page.url);
  const link = (item?: Item) => (item && typeof item.name === 'string' ? { name: item.name, url: item.url, description: typeof item.description === 'string' ? item.description : undefined } : undefined);
  return { path: page.path, hasContents: Boolean(contents?.toc.length), neighbours: { previous: link(near.previous), next: link(near.next) }, url: page.url, title: page.data.title, description: page.data.description ?? '', updated: page.data.updated, crumbs };
}

export function loader({ params }: Route.LoaderArgs) {
  return pageData(params);
}

export async function clientLoader({ serverLoader }: Route.ClientLoaderArgs) {
  const data = await serverLoader();
  await docs.getPage(data.path)?.preload();
  return data;
}

export function meta({ loaderData: data }: Route.MetaArgs) {
  if (!data) return [{ title: 'Mitoshi' }];
  return seo({ path: data.url, title: `Mitoshi docs · ${data.title}`, description: data.description, crumbs: data.crumbs, doc: { updated: data.updated } });
}

type Neighbours = { previous?: { name: string; url: string; description?: string }; next?: { name: string; url: string; description?: string } };

function Content({ path, neighbours }: { path: string; neighbours: Neighbours }) {
  const page = docs.getPage(path);
  if (!page) throw new Error(`unknown page: ${path}`);
  const { toc } = use(page.load());
  const Mdx = page.body;
  return (
    <DocsPage toc={toc} full={page.full} breadcrumb={{ enabled: false }} footer={{ items: neighbours }}>
      <DocsTitle id="main">{page.title}</DocsTitle>
      <DocsDescription>{page.description}</DocsDescription>
      <DocsBody className={path === 'index.mdx' ? 'has-rows' : undefined}>
        <Mdx components={useMDXComponents()} />
      </DocsBody>
    </DocsPage>
  );
}

export default function Page({ loaderData }: Route.ComponentProps) {
  const base = baseOptions();
  useEffect(() => preloadAllDocsPages(), []);
  return (
    <>
      <DocsLayout {...base} nav={{ ...base.nav, mode: 'top' }} slots={{ header: DocsHeader }} tabs={false} tree={pageTree} containerProps={{ className: loaderData.hasContents ? undefined : 'no-contents' }}>
        <Content path={loaderData.path} neighbours={loaderData.neighbours} />
      </DocsLayout>
      <SiteFooter />
      <GlyphSprite />
    </>
  );
}
