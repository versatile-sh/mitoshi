import { createContext, use } from 'react';
import { en, type Messages } from '@/messages/en';

/** The sentences of the page in the language of its address. */
export const TextContext = createContext<Messages>(en);

export const useText = (): Messages => use(TextContext);

/** What the route of a language carries: every sentence of the site in it. */
export type LanguageHandle = { text: Messages };

const carries = (handle: unknown): handle is LanguageHandle => typeof handle === 'object' && handle !== null && 'text' in handle;

/** The sentences for the routes of one page: those of its language, or English at the root. */
export function textOf(matches: readonly ({ handle?: unknown } | undefined)[]): Messages {
  return matches.map((match) => match?.handle).find(carries)?.text ?? en;
}

/** The words that the layout of the docs brings itself, by the keys it asks for. */
export const layoutWords = ({ docs, page }: Messages): Record<string, string> => ({
  'On this page(table of contents)': docs.contents,
  'Previous Page(pagination)': docs.previous,
  'Next Page(pagination)': docs.next,
  'Search(search dialog)': docs.find,
  'No results found(search dialog)': docs.nothing,
  'Search failed(search dialog)': docs.failed,
  'Search failed, showing results for {query}(search dialog)': docs.older,
  'Close Search(search dialog)(aria-label)': docs.closeSearch,
  'Copy Text(code block)(aria-label)': page.copy,
  'Copied Text(code block)(aria-label)': page.copied,
  'Copy Anchor Link(heading anchor)(aria-label)': docs.link,
  'Copied Anchor Link(heading anchor)(aria-label)': docs.linked,
});
