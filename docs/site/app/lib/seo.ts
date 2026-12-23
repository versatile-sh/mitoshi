import type { MetaDescriptor } from 'react-router';
import { en, type Messages } from '@/messages/en';
import { inEveryLanguage, languageOf, languages, pathIn, plainPath } from '../../src/languages';
import { org, repoUrl, siteUrl } from './shared';

type Crumb = { name: string; path: string };
type Post = { published: string; author: string };
type Doc = { updated?: string };
type PageSeo = { path: string; title: string; description: string; text?: Messages; ogTitle?: string; crumbs?: Crumb[]; post?: Post; doc?: Doc; extra?: Record<string, unknown>[] };

const urlOf = (path: string) => `${siteUrl}${path === '/' ? '' : path}`;

const organization = { '@type': 'Organization', '@id': `${org.url}/#organization`, name: org.name, url: org.url, logo: `${siteUrl}/favicon.svg`, sameAs: [org.github] };
const website = { '@type': 'WebSite', '@id': `${siteUrl}/#website`, url: siteUrl, name: 'Mitoshi', inLanguage: languages.map(({ tag }) => tag), publisher: { '@id': organization['@id'] } };

/** The same page in every language, for a search engine; English stands for a reader of any other one. */
function alternates(path: string): MetaDescriptor[] {
  if (!inEveryLanguage(path)) return [];
  const link = (hrefLang: string, prefix: string) => ({ tagName: 'link', rel: 'alternate', hrefLang, href: urlOf(pathIn({ prefix }, path)) });
  return [...languages.map(({ tag, prefix }) => link(tag, prefix)), link('x-default', '')];
}

/** Search and social metadata of one page: title, description, canonical, languages, Open Graph, Twitter and JSON-LD. */
export function seo({ path, title, description, text = en, ogTitle = title, crumbs, post, doc, extra = [] }: PageSeo): MetaDescriptor[] {
  const language = languageOf(path);
  const page = plainPath(path);
  const url = urlOf(path);
  const isHome = page === '/';
  const isDoc = page === '/docs' || page.startsWith('/docs/');
  const isBlog = page === '/blog' || page.startsWith('/blog/');
  const graph: Record<string, unknown>[] = [organization, ...(isHome ? [website] : []), ...extra];
  const ogImage = `${siteUrl}/og-${isDoc ? 'docs' : isBlog ? 'blog' : 'home'}${language.prefix.replace('/', '-')}.png`;
  const imageAlt = isDoc ? 'Mitoshi documentation' : isBlog ? 'Mitoshi blog: notes on CI observability, governance and coding agents' : `Mitoshi: ${text.hero.title}`;
  if (isDoc) {
    graph.push({
      '@type': 'TechArticle',
      headline: title,
      description,
      url,
      mainEntityOfPage: url,
      inLanguage: 'en',
      image: ogImage,
      ...(doc?.updated ? { dateModified: doc.updated } : {}),
      isPartOf: { '@id': website['@id'] },
      author: { '@id': organization['@id'] },
      publisher: { '@id': organization['@id'] },
    });
  }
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
    ...alternates(path),
    ...(isDoc ? [{ tagName: 'link', rel: 'alternate', type: 'text/markdown', href: `${url}.md` }] : []),
    { property: 'og:type', content: post || isDoc ? 'article' : 'website' },
    { property: 'og:site_name', content: 'Mitoshi' },
    { property: 'og:title', content: ogTitle },
    { property: 'og:description', content: description },
    { property: 'og:url', content: url },
    { property: 'og:locale', content: language.locale },
    ...(post ? [{ property: 'article:published_time', content: post.published }, { property: 'article:modified_time', content: post.published }, { property: 'article:author', content: post.author }] : []),
    ...(doc?.updated ? [{ property: 'article:modified_time', content: doc.updated }] : []),
    { property: 'og:image', content: ogImage },
    { property: 'og:image:width', content: '1200' },
    { property: 'og:image:height', content: '630' },
    { property: 'og:image:alt', content: imageAlt },
    { name: 'twitter:card', content: 'summary_large_image' },
    { name: 'twitter:title', content: ogTitle },
    { name: 'twitter:description', content: description },
    { name: 'twitter:image', content: ogImage },
    { name: 'twitter:image:alt', content: imageAlt },
    { 'script:ld+json': { '@context': 'https://schema.org', '@graph': graph } },
  ];
}

/** The structured data of the landing page: the software itself. */
export function softwareApplication(description: string) {
  return {
    '@type': ['SoftwareApplication', 'SoftwareSourceCode'],
    '@id': `${siteUrl}/#software`,
    name: 'Mitoshi',
    applicationCategory: 'DeveloperApplication',
    operatingSystem: 'Linux, macOS, Windows',
    description,
    url: siteUrl,
    image: `${siteUrl}/og-home.png`,
    license: 'https://opensource.org/licenses/MIT',
    isAccessibleForFree: true,
    offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
    programmingLanguage: 'Go',
    codeRepository: repoUrl,
    sameAs: [repoUrl],
    author: { '@id': organization['@id'] },
    publisher: { '@id': organization['@id'] },
  };
}

/** The structured data of the FAQ: each question with its answer. */
export function faqPage(items: readonly { q: string; a: string }[]) {
  return { '@type': 'FAQPage', mainEntity: items.map((i) => ({ '@type': 'Question', name: i.q, acceptedAnswer: { '@type': 'Answer', text: i.a.replaceAll('`', '') } })) };
}
