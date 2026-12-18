import type { Route } from './+types/docs';
import { use } from 'react';
import { DocsLayout } from 'fumadocs-ui/layouts/notebook';
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from 'fumadocs-ui/layouts/notebook/page';
import { getBreadcrumbItems } from 'fumadocs-core/breadcrumb';
import { docs, source } from '@/lib/source';
import { baseOptions } from '@/lib/layout.shared';
import { DocsHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { useMDXComponents } from '@/components/mdx';
import { seo } from '@/lib/seo';

function pageData(params: { '*'?: string }) {
  const slugs = (params['*'] ?? '').split('/').filter((v) => v.length > 0);
  const page = source.getPage(slugs);
  if (!page) throw new Response('Not found', { status: 404 });
  const crumbs = getBreadcrumbItems(page.url, source.getPageTree(), { includePage: true, includeRoot: true })
    .filter((c) => typeof c.name === 'string' && c.url)
    .map((c) => ({ name: c.name as string, path: c.url! }));
  return { path: page.path, url: page.url, title: page.data.title, description: page.data.description ?? '', crumbs };
}

export function loader({ params }: Route.LoaderArgs) {
  return pageData(params);
}

export async function clientLoader({ params }: Route.ClientLoaderArgs) {
  const data = pageData(params);
  await docs.getPage(data.path)!.preload();
  return data;
}

export function meta({ loaderData: data }: Route.MetaArgs) {
  if (!data) return [{ title: 'Mitoshi' }];
  return seo({ path: data.url, title: `${data.title} · Mitoshi docs`, description: data.description, crumbs: data.crumbs });
}

function Content({ path }: { path: string }) {
  const page = docs.getPage(path);
  if (!page) throw new Error(`unknown page: ${path}`);
  const { toc } = use(page.load());
  const Mdx = page.body;
  return (
    <DocsPage toc={toc} full={page.full}>
      <DocsTitle>{page.title}</DocsTitle>
      <DocsDescription>{page.description}</DocsDescription>
      <DocsBody>
        <Mdx components={useMDXComponents()} />
      </DocsBody>
    </DocsPage>
  );
}

export default function Page({ loaderData }: Route.ComponentProps) {
  const base = baseOptions();
  return (
    <>
      <DocsLayout {...base} nav={{ ...base.nav, mode: 'top' }} slots={{ header: DocsHeader }} tabs={false} tree={source.getPageTree()}>
        <Content path={loaderData.path} />
      </DocsLayout>
      <SiteFooter />
    </>
  );
}
