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
