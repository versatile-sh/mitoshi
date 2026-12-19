import './blog.css';
import { ArrowRight } from '@/components/icons';
import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { Link } from '@/components/site-link';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { baseOptions } from '@/lib/layout.shared';
import { blogSource } from '@/lib/blog-source';
import { seo } from '@/lib/seo';
import { siteUrl } from '@/lib/shared';

const title = 'Mitoshi · Blog';
const description = 'Notes from the Mitoshi team on CI observability, governance and audit, and using Mitoshi from a coding agent.';

export function loader() {
  return blogSource
    .getPages()
    .map((p) => ({ url: p.url, title: p.data.title, description: p.data.description ?? '', date: p.data.date, author: p.data.author }))
    .sort((a, b) => b.date.localeCompare(a.date));
}

export function meta() {
  return seo({
    path: '/blog',
    title,
    description,
    crumbs: [
      { name: 'Mitoshi', path: '' },
      { name: 'Blog', path: '/blog' },
    ],
    extra: [{ '@type': 'Blog', name: 'Mitoshi blog', url: `${siteUrl}/blog`, description, inLanguage: 'en' }],
  });
}

const format = (date: string) => new Date(date).toLocaleDateString('en', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });

export default function Blog({ loaderData: posts }: { loaderData: ReturnType<typeof loader> }) {
  return (
    <HomeLayout {...baseOptions()} slots={{ header: SiteHeader, container: PageShell }}>
      <main id="main" className="frame page-main blog">
        <header className="blog-head">
          <h1>Blog</h1>
          <p className="lead">{description}</p>
        </header>
        <ul className="blog-list">
          {posts.map((post) => (
            <li key={post.url}>
              <article>
                <p className="blog-meta">
                  <time dateTime={post.date}>{format(post.date)}</time>
                  <span>{post.author}</span>
                </p>
                <div>
                  <h2>
                    <Link to={post.url}>{post.title}</Link>
                  </h2>
                  <p>{post.description}</p>
                </div>
                <ArrowRight aria-hidden="true" />
              </article>
            </li>
          ))}
        </ul>
      </main>
      <SiteFooter />
    </HomeLayout>
  );
}
