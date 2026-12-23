import './blog.css';
import { CaretDown } from '@/components/icons';
import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { useLocation } from 'react-router';
import { Link } from '@/components/site-link';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { baseOptions } from '@/lib/layout.shared';
import { blogSource } from '@/lib/blog-source';
import { seo } from '@/lib/seo';
import { siteUrl } from '@/lib/shared';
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
    crumbs: [
      { name: 'Mitoshi', path: language.prefix },
      { name: text.header.blog, path },
    ],
    extra: [{ '@type': 'Blog', name: text.blog.name, url: `${siteUrl}${path}`, description: text.blog.text, inLanguage: language.tag }],
  });
}

export default function Blog({ loaderData: posts }: Route.ComponentProps) {
  const text = useText();
  const language = languageOf(useLocation().pathname);
  const lang = language === languages[0] ? undefined : languages[0].tag;
  return (
    <HomeLayout {...baseOptions()} slots={{ header: SiteHeader, container: PageShell }}>
      <main id="main" className="page-main">
        <header className="blog-head">
          <h1>{text.header.blog}</h1>
          <p className="lead">{text.blog.text}</p>
          {lang && <p className="as-written">{text.blog.english}</p>}
        </header>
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
                <CaretDown aria-hidden="true" />
              </article>
            </li>
          ))}
        </ul>
      </main>
      <SiteFooter />
    </HomeLayout>
  );
}
