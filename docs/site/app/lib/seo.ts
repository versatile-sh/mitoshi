import type { MetaDescriptor } from 'react-router';
import { meta as siteMeta, org, siteUrl } from './shared';

type Crumb = { name: string; path: string };
type Post = { published: string; author: string };
type PageSeo = { path: string; title: string; description: string; ogTitle?: string; ogDescription?: string; crumbs?: Crumb[]; post?: Post; extra?: Record<string, unknown>[] };

const ogImage = `${siteUrl}/og.png`;

const organization = { '@type': 'Organization', '@id': `${org.url}/#organization`, name: org.name, url: org.url, sameAs: [org.github] };

/** Search and social metadata of one page: title, description, canonical, Open Graph, Twitter and JSON-LD. */
export function seo({ path, title, description, ogTitle, ogDescription, crumbs, post, extra = [] }: PageSeo): MetaDescriptor[] {
  const url = `${siteUrl}${path}`;
  const graph: Record<string, unknown>[] = [organization, ...extra];
  if (path.startsWith('/docs/')) graph.push({ '@type': 'TechArticle', headline: title, description, url, inLanguage: 'en', publisher: { '@id': organization['@id'] } });
  if (post) {
    graph.push({
      '@type': 'BlogPosting',
      headline: title,
      description,
      url,
      mainEntityOfPage: url,
      datePublished: post.published,
      dateModified: post.published,
      inLanguage: 'en',
      image: ogImage,
      author: { '@type': 'Organization', name: post.author, url: org.url },
      publisher: { '@id': organization['@id'] },
    });
  }
  if (crumbs?.length) {
    graph.push({ '@type': 'BreadcrumbList', itemListElement: crumbs.map((c, i) => ({ '@type': 'ListItem', position: i + 1, name: c.name, item: `${siteUrl}${c.path}` })) });
  }
  return [
    { title },
    { name: 'description', content: description },
    { tagName: 'link', rel: 'canonical', href: url },
    { property: 'og:type', content: path === '' ? 'website' : 'article' },
    { property: 'og:site_name', content: 'Mitoshi' },
    { property: 'og:title', content: ogTitle ?? title },
    { property: 'og:description', content: ogDescription ?? description },
    { property: 'og:url', content: url },
    { property: 'og:locale', content: 'en_US' },
    ...(post ? [{ property: 'article:published_time', content: post.published }, { property: 'article:author', content: post.author }] : []),
    { property: 'og:image', content: ogImage },
    { property: 'og:image:width', content: '1200' },
    { property: 'og:image:height', content: '630' },
    { property: 'og:image:alt', content: 'Mitoshi: GitHub Actions runs, live and AI-ready' },
    { name: 'twitter:card', content: 'summary_large_image' },
    { name: 'twitter:title', content: ogTitle ?? title },
    { name: 'twitter:description', content: ogDescription ?? description },
    { name: 'twitter:image', content: ogImage },
    { 'script:ld+json': { '@context': 'https://schema.org', '@graph': graph } },
  ];
}

/** The structured data of the landing page: the software itself. */
export function softwareApplication() {
  return {
    '@type': 'SoftwareApplication',
    name: 'Mitoshi',
    applicationCategory: 'DeveloperApplication',
    description: siteMeta.description,
    url: siteUrl,
    license: 'https://opensource.org/licenses/MIT',
    programmingLanguage: 'Go',
    author: { '@id': organization['@id'] },
  };
}

/** The structured data of the FAQ: each question with its answer. */
export function faqPage(items: readonly { q: string; a: string }[]) {
  return { '@type': 'FAQPage', mainEntity: items.map((i) => ({ '@type': 'Question', name: i.q, acceptedAnswer: { '@type': 'Answer', text: i.a.replaceAll('`', '') } })) };
}
