import { languagesOf } from './find';
import { addressOf } from './site';

/** The languages of the site. The first one stands at the root; every other one under its prefix, with a route file of its id. `tongue` is its name in `family.ts`. */
export const languages = [
  { id: 'en', tongue: 'en', prefix: '', tag: 'en', locale: 'en_US', name: 'English' },
  { id: 'pt-br', tongue: 'pt', prefix: '/pt-br', tag: 'pt-BR', locale: 'pt_BR', name: 'Português' },
] as const;

export type Language = (typeof languages)[number];

const under = (path: string, prefix: string) => path === prefix || path.startsWith(`${prefix}/`) || path.startsWith(`${prefix}#`);

/** The language of an address. */
export function languageOf(path: string): Language {
  return languages.find(({ prefix }) => prefix && under(path, prefix)) ?? languages[0];
}

/** An address without the prefix of its language: the same for a page in every language. */
export function plainPath(path: string): string {
  const plain = path.slice(languageOf(path).prefix.length);
  return plain.startsWith('/') ? plain : `/${plain}`;
}

/** The address of a page in one language. */
export function pathIn({ prefix }: { prefix: string }, path: string): string {
  const plain = plainPath(path);
  return prefix && /^\/(#|$)/.test(plain) ? `${prefix}${plain.slice(1)}` : `${prefix}${plain}`;
}

/** The address of a page in every language, for its head and for the sitemap. A page in one language names none. */
export const versionsOf = (path: string, isTranslated: boolean): Record<string, string> =>
  isTranslated ? languagesOf((tongue) => addressOf(pathIn(languages.find((language) => language.tongue === tongue)!, path))) : {};

/** The parts of the site whose routes draw a missing page themselves, with the addresses that each one answers. */
const parts = [
  { at: '/docs', answers: /^\/docs\/./ },
  { at: '/blog', answers: /^\/blog\/[^/]+$/ },
];

/** Every missing page. Each one is drawn by the route that answers its addresses, so the browser takes it over as it is. */
export const missingPages: string[] = languages.flatMap((language) => ['', ...parts.map(({ at }) => at)].map((at) => pathIn(language, `${at}/404`)));

/** The missing page that stands for an address without a page. */
export function missingFor(path: string): string {
  const part = parts.find(({ answers }) => answers.test(plainPath(path)));
  return pathIn(languageOf(path), `${part?.at ?? ''}/404`);
}

const everywhere = /^\/(#|$|(docs|blog)(\/|#|$))/;

/** Whether a page has an address in every language. What nobody translated yet stands there in English, inside the words of that language. */
export const inEveryLanguage = (path: string): boolean => everywhere.test(plainPath(path));

/** Where a link leads from a page in one language: to the same language when the target has it. */
export const linkIn = (language: Language, to: string): string => (to.startsWith('/') && inEveryLanguage(to) ? pathIn(language, to) : to);

/** The first language a browser asks for that the site has. */
export function wantedOf(asked: readonly string[]): Language | undefined {
  const known = asked.map((tag) => languages.find((language) => language.tag.split('-')[0] === tag.toLowerCase().split('-')[0]));
  return known.find((language) => language !== undefined);
}

/** The end of the name of a file that exists once for each language, such as a share card. */
export const suffixOf = ({ prefix }: { prefix: string }): string => prefix.replace('/', '-');

/** Where the search index of the docs in one language is served. */
export const searchFile = (language: { prefix: string }): string => `/api/search${suffixOf(language)}`;

/** A day as a reader of a language writes it. */
export const dayIn = ({ tag }: Language, date: string): string => new Date(date).toLocaleDateString(tag, { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });
