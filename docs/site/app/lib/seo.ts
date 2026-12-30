import type { MetaDescriptor } from 'react-router';
import { en, type Messages } from '@/messages/en';
import { article, breadcrumbs, headTags, software } from '../../src/find';
import { languageOf, languages, pathIn, plainPath, suffixOf, versionsOf, type Language } from '../../src/languages';
import { addressOf, appName, repoUrl } from './shared';

type Step = { name: string; path: string };
type Article = { headline: string; published?: string; updated: string };
type PageSeo = { path: string; title: string; description: string; text?: Messages; written?: readonly string[]; article?: Article; steps?: readonly Step[]; extra?: readonly object[] };

const sectionOf = (path: string) => (['docs', 'blog'] as const).find((section) => section === plainPath(path).split('/')[1]) ?? 'home';

const cardOf = (section: string, language: Language) => addressOf(`/og-${section}${suffixOf(language)}.png`);

/** The head of one page. `steps` lead to it from the landing page. A page that is not written in the language of its address names the English one as the original. */
export function seo({ path, title, description, text = en, written = languages.map(({ id }) => id), article: dates, steps = [], extra = [] }: PageSeo): MetaDescriptor[] {
  const language = languageOf(path);
  const own = written.includes(language.id) ? language : languages[0];
  const addressIn = (to: string) => addressOf(pathIn(own, to));
  const url = addressIn(path);
  const section = sectionOf(path);
  const image = cardOf(section, language);
  return headTags({
    id: 'mitoshi',
    title,
    description,
    url,
    locale: own.locale,
    image,
    imageAlt: section === 'home' ? `${appName}: ${text.hero.title}` : text.cards[section].alt,
    languages: versionsOf(path, written.length > 1),
    markdown: dates ? `${url}.md` : undefined,
    article: dates,
    graph: [
      ...extra,
      ...(dates ? [article({ id: 'mitoshi', type: section === 'docs' ? 'TechArticle' : 'BlogPosting', description, url, language: own.tag, image, ...dates })] : []),
      ...(steps.length ? [breadcrumbs([{ name: appName, path: '/' }, ...steps].map((step) => ({ name: step.name, url: addressIn(step.path) })))] : []),
    ],
  });
}

/** The structured data of the landing page: the software itself. */
export const softwareApplication = (language: Language) => software({ id: 'mitoshi', tongue: language.tongue, repo: repoUrl, systems: 'Linux, macOS, Windows', language: 'Go', image: cardOf('home', language) });

/** The structured data of the FAQ: each question with its answer. */
export function faqPage(items: readonly { q: string; a: string }[]) {
  return { '@type': 'FAQPage', mainEntity: items.map((i) => ({ '@type': 'Question', name: i.q, acceptedAnswer: { '@type': 'Answer', text: i.a.replaceAll('`', '') } })) };
}
