import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { languages, type Language } from './languages';
import { groups, routeOf, type Entry } from './nav';

const repo = join(import.meta.dir, '../../..');

/** Where the translation of a document stands: `docs/guide/x.md` becomes `docs/pt-br/guide/x.md`. */
export const translationOf = ({ id }: Language, source: string): string => source.replace(/^docs\//, `docs/${id}/`);

/** Whether a page of the docs is written in a language. A part of a document and the generated reference exist in English only. */
export function isWritten(language: Language, { source, section, kind }: Entry): boolean {
  if (language === languages[0]) return true;
  return !section && !kind && existsSync(join(repo, translationOf(language, source)));
}

const entries = new Map(groups.flatMap((group) => group.entries.map((entry) => [routeOf(group, entry), entry] as const)));

/** The languages a page is written in, by its address without a prefix. The posts of the blog are in English only. */
export function languagesOf(path: string): Language[] {
  const entry = entries.get(path);
  if (entry) return languages.filter((language) => isWritten(language, entry));
  return path.startsWith('/blog/') ? [languages[0]] : [...languages];
}

/** Every document the site reads: the sources of the menu and their translations. */
export const documents = (): string[] => [
  ...new Set(groups.flatMap(({ entries }) => entries.flatMap((entry) => [entry.source, ...languages.slice(1).filter((language) => isWritten(language, entry)).map((language) => translationOf(language, entry.source))]))),
].sort();
