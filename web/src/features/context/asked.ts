import { createExternalStore } from '../../lib/externalStore'
import type { Question } from './Questions'

/** The change that waits for an answer, wherever it was chosen; `turn` tells two equal questions apart. */
export const asked = createExternalStore<{ turn: number; question: Question } | null>(null)

/** Asks before something is changed: the host of the menus shows the question. */
export const ask = (question: Question): void =>
  asked.update((last) => ({ turn: (last?.turn ?? 0) + 1, question }))
