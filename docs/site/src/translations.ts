import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { languages, type Language } from './languages';
import { groups, routeOf, type Entry } from './nav';

const repo = join(import.meta.dir, '../../..');

/** Where the translation of a document stands: `docs/guide/x.md` becomes `docs/pt-br/guide/x.md`. */
export const translationOf = ({ id }: Language, source: string): string => source.replace(/^docs\//, `docs/${id}/`);

/** The English document that a translation stands for, which is the document itself when it is not one. */
export const originalOf = (source: string): string => languages.slice(1).reduce((path, { id }) => path.replace(`docs/${id}/`, 'docs/'), source);

/** Whether a page of the docs is written in a language. The generated reference exists in English only. */
export function isWritten(language: Language, { source, kind }: Entry): boolean {
  if (language === languages[0]) return true;
  return !kind && existsSync(join(repo, translationOf(language, source)));
}

const entries = new Map(groups.flatMap((group) => group.entries.map((entry) => [routeOf(group, entry), entry] as const)));

/** The languages a page is written in, by its address without a prefix. The posts of the blog are in English only. */
export function languagesOf(path: string): Language[] {
  const entry = entries.get(path);
  if (entry) return languages.filter((language) => isWritten(language, entry));
  return path.startsWith('/blog/') ? [languages[0]] : [...languages];
}

/** The line of the menu that holds the words of a page which are not in its document, such as its description. */
export const lineOf = ({ slug }: Entry): string => `docs/site/src/nav.ts#${slug}`;

/** The first page of the docs in one language. */
export const firstPageOf = (language: Language): string => `docs/site/content/pages/index${language === languages[0] ? '' : `.${language.id}`}.mdx`;

/** The sentences of the landing page in one language. */
export const messagesOf = ({ id }: Language): string => `docs/site/app/messages/${id}.ts`;

const sourcesOf = (entry: Entry) => [entry.source, lineOf(entry), ...languages.slice(1).filter((language) => isWritten(language, entry)).map((language) => translationOf(language, entry.source))];

/** Everything whose day the site names: each document of the menu with its translations and its line, and the pages that the site writes itself. */
export const documents = (): string[] => [
  ...new Set([...groups.flatMap(({ entries }) => entries.flatMap(sourcesOf)), ...languages.flatMap((language) => [firstPageOf(language), messagesOf(language)])]),
].sort();
