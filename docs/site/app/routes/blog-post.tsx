import '../prose.css';
import './blog.css';
import type { Route } from './+types/blog-post';
import { use } from 'react';
import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { useLocation } from 'react-router';
import { DocsBody } from 'fumadocs-ui/layouts/notebook/page';
import { Link } from '@/components/site-link';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { useMDXComponents } from '@/components/mdx';
import { baseOptions } from '@/lib/layout.shared';
import { blogDocs, blogSource } from '@/lib/blog-source';
import { seo } from '@/lib/seo';
import { textOf, useText } from '@/lib/text';
import { dayIn, languageOf, languages, pathIn } from '../../src/languages';
import NotFound from './not-found';

const [english] = languages;

function postData(slug: string | undefined) {
  const page = blogSource.getPage([slug ?? '']);
  if (!page) return null;
  return { path: page.path, url: page.url, title: page.data.title, description: page.data.description ?? '', date: page.data.date, author: page.data.author };
}

export function loader({ params }: Route.LoaderArgs) {
  return postData(params.slug);
}

export async function clientLoader({ params }: Route.ClientLoaderArgs) {
  const data = postData(params.slug);
  if (data) await blogDocs.getPage(data.path)!.preload();
  return data;
}

export function meta({ loaderData: data, matches, location }: Route.MetaArgs) {
  if (!data) return [];
  const text = textOf(matches);
  const language = languageOf(location.pathname);
  return seo({
    path: pathIn(language, data.url),
    text,
    written: [english.id],
    title: `${text.blog.name} · ${data.title}`,
    description: data.description,
    post: { published: data.date, author: data.author },
    crumbs: [
      { name: 'Mitoshi', path: language.prefix },
      { name: text.header.blog, path: pathIn(language, '/blog') },
      { name: data.title, path: pathIn(language, data.url) },
    ],
  });
}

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

function Article({ post }: { post: NonNullable<ReturnType<typeof postData>> }) {
  const { blog: text, docs } = useText();
  const language = languageOf(useLocation().pathname);
  return (
    <HomeLayout {...baseOptions()} slots={{ header: SiteHeader, container: PageShell }}>
      <main id="main" className="page-main">
        <article className="post" lang={language === english ? undefined : english.tag}>
          <h1>{post.title}</h1>
          <p>{post.description}</p>
          <p className="post-meta" lang={language.tag}>
            <time dateTime={post.date}>{dayIn(language, post.date)}</time>, {post.author}. <Link to="/blog">{text.all}</Link>
          </p>
          {language !== english && (
            <p className="as-written" lang={language.tag}>
              {docs.english}
            </p>
          )}
          <Body path={post.path} />
        </article>
      </main>
      <SiteFooter />
    </HomeLayout>
  );
}

export default function Post({ loaderData: post }: Route.ComponentProps) {
  return post ? <Article post={post} /> : <NotFound />;
}
