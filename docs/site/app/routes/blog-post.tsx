import '../text.css';
import './blog.css';
import type { Route } from './+types/blog-post';
import { use } from 'react';
import { useLocation } from 'react-router';
import { DocsBody } from 'fumadocs-ui/layouts/notebook/page';
import { Link } from '@/components/site-link';
import { PageShell } from '@/components/page-shell';
import { AsWritten } from '@/components/ui';
import { useMDXComponents } from '@/components/mdx';
import { blogDocs, blogSource } from '@/lib/blog-source';
import { Clay } from '@/kit';
import { clay } from '@/kit/clay-pieces';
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
    title: `${data.title} · ${text.blog.name}`,
    description: data.description,
    article: { headline: data.title, published: data.date, updated: data.date },
    steps: [
      { name: text.header.blog, path: '/blog' },
      { name: data.title, path: data.url },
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
    <PageShell>
      <main id="main">
        <article className="post" lang={language === english ? undefined : english.tag}>
          <Clay piece={clay.envelopeViolet} size="var(--clay-head)" first />
          <h1>{post.title}</h1>
          <p className="post-say">{post.description}</p>
          <p className="post-meta" lang={language.tag}>
            <time dateTime={post.date}>{dayIn(language, post.date)}</time>, {post.author}. <Link to="/blog">{text.all}</Link>
          </p>
          {language !== english && (
            <AsWritten lang={language.tag}>{docs.english}</AsWritten>
          )}
          <Body path={post.path} />
        </article>
      </main>
    </PageShell>
  );
}

export default function Post({ loaderData: post }: Route.ComponentProps) {
  return post ? <Article post={post} /> : <NotFound />;
}
