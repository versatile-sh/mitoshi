import '../prose.css';
import './blog.css';
import { ArrowRight } from '@/components/icons';
import type { Route } from './+types/blog-post';
import { use } from 'react';
import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { DocsBody } from 'fumadocs-ui/layouts/notebook/page';
import { Link } from '@/components/site-link';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { useMDXComponents } from '@/components/mdx';
import { baseOptions } from '@/lib/layout.shared';
import { blogDocs, blogSource } from '@/lib/blog-source';
import { seo } from '@/lib/seo';

function postData(slug: string | undefined) {
  const page = blogSource.getPage([slug ?? '']);
  if (!page) throw new Response('Not found', { status: 404 });
  return { path: page.path, url: page.url, title: page.data.title, description: page.data.description ?? '', date: page.data.date, author: page.data.author };
}

export function loader({ params }: Route.LoaderArgs) {
  return postData(params.slug);
}

export async function clientLoader({ params }: Route.ClientLoaderArgs) {
  const data = postData(params.slug);
  await blogDocs.getPage(data.path)!.preload();
  return data;
}

export function meta({ loaderData: data }: Route.MetaArgs) {
  if (!data) return [{ title: 'Mitoshi' }];
  return seo({
    path: data.url,
    title: `Mitoshi blog · ${data.title}`,
    description: data.description,
    post: { published: data.date, author: data.author },
    crumbs: [
      { name: 'Mitoshi', path: '' },
      { name: 'Blog', path: '/blog' },
      { name: data.title, path: data.url },
    ],
  });
}

const format = (date: string) => new Date(date).toLocaleDateString('en', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });

function Body({ path }: { path: string }) {
  const page = blogDocs.getPage(path);
  if (!page) throw new Error(`unknown post: ${path}`);
  use(page.load());
  const Mdx = page.body;
  return (
    <DocsBody>
      <Mdx components={useMDXComponents()} />
    </DocsBody>
  );
}

export default function Post({ loaderData: post }: Route.ComponentProps) {
  return (
    <HomeLayout {...baseOptions()} slots={{ header: SiteHeader, container: PageShell }}>
      <main id="main" className="frame page-main blog">
        <article className="blog-post">
          <nav aria-label="Breadcrumb" className="blog-back">
            <Link to="/blog"><ArrowRight /> All posts</Link>
          </nav>
          <header className="blog-head">
            <h1>{post.title}</h1>
            <p className="lead">{post.description}</p>
            <p className="blog-meta">
              <time dateTime={post.date}>{format(post.date)}</time> · {post.author}
            </p>
          </header>
          <Body path={post.path} />
        </article>
      </main>
      <SiteFooter />
    </HomeLayout>
  );
}
