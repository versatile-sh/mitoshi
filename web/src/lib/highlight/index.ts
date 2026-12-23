import { bring } from '../bring'
import { createExternalStore, useExternalStore } from '../externalStore'
import type { Language, Token } from './tokenize'

export type { Language, Token, TokenKind } from './tokenize'

/** The syntax highlighter, loaded on demand; it returns plain data tokens and never markup. */
export type Highlighter = {
  languageOf: (filename: string) => Language | null
  tokenize: (lang: Language, line: string) => Token[]
}

type State = { status: 'idle' } | { status: 'ready'; highlighter: Highlighter } | { status: 'failed' }

const store = createExternalStore<State>({ status: 'idle' })

let pending: Promise<void> | null = null

/** Fetches the highlighter chunk once; a failed fetch leaves the code plain and is tried again on the next call. */
export const loadHighlighter = (): Promise<void> => {
  if (store.get().status === 'ready') return Promise.resolve()
  pending ??= bring(() => import('./tokenize'), false).then(
    ({ languageOf, tokenize }) => store.set({ status: 'ready', highlighter: { languageOf, tokenize } }),
    () => {
      pending = null
      store.set({ status: 'failed' })
    },
  )
  return pending
}

/** The highlighter once its chunk has loaded, or null before that and when it failed; mounting the first user starts the load. */
export const useHighlighter = (): Highlighter | null => {
  const state = useExternalStore(store)
  if (state.status === 'idle') void loadHighlighter()
  return state.status === 'ready' ? state.highlighter : null
}

/** Forgets the loaded highlighter; for tests. */
export const resetHighlighter = (): void => {
  pending = null
  store.set({ status: 'idle' })
}
