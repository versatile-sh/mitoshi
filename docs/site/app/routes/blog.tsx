import './blog.css';
import { useLocation } from 'react-router';
import { Link } from '@/components/site-link';
import { PageShell } from '@/components/page-shell';
import { AsWritten } from '@/components/ui';
import { blogSource } from '@/lib/blog-source';
import { Clay, Icon, PageHead } from '@/kit';
import { clay } from '@/kit/clay-pieces';
import { seo } from '@/lib/seo';
import { addressOf } from '@/lib/shared';
import { textOf, useText } from '@/lib/text';
import { dayIn, languageOf, languages, pathIn } from '../../src/languages';
import type { Route } from './+types/blog';

export function loader() {
  return blogSource
    .getPages()
    .map((p) => ({ url: p.url, title: p.data.title, description: p.data.description ?? '', date: p.data.date, author: p.data.author }))
    .sort((a, b) => b.date.localeCompare(a.date));
}

export function meta({ matches, location }: Route.MetaArgs) {
  const text = textOf(matches);
  const language = languageOf(location.pathname);
  const path = pathIn(language, '/blog');
  return seo({
    path,
    text,
    title: text.blog.title,
    description: text.blog.text,
    steps: [{ name: text.header.blog, path }],
    extra: [{ '@type': 'Blog', name: text.blog.name, url: addressOf(path), description: text.blog.text, inLanguage: language.tag }],
  });
}

export default function Blog({ loaderData: posts }: Route.ComponentProps) {
  const text = useText();
  const language = languageOf(useLocation().pathname);
  const lang = language === languages[0] ? undefined : languages[0].tag;
  return (
    <PageShell>
      <main id="main" className="k-page blog">
        <div className="leaf-head">
          <Clay piece={clay.pencilViolet} size="var(--clay-head)" first />
          <PageHead name={text.header.blog} say={text.blog.text}>
            {lang && <AsWritten>{text.blog.english}</AsWritten>}
          </PageHead>
        </div>
        <ul className="blog-list">
          {posts.map((post) => (
            <li key={post.url}>
              <article>
                <time dateTime={post.date}>{dayIn(language, post.date)}</time>
                <div lang={lang}>
                  <h2>
                    <Link to={post.url}>{post.title}</Link>
                  </h2>
                  <p>{post.description}</p>
                </div>
                <Icon name="caret-right" />
              </article>
            </li>
          ))}
        </ul>
      </main>
    </PageShell>
  );
}
