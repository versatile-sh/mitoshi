import { createExternalStore } from '../../lib/externalStore'
import type { Question } from './Questions'

/** The change that waits for an answer, wherever it was chosen; `turn` tells two equal questions apart. */
export const asked = createExternalStore<{ turn: number; question: Question } | null>(null)

/** Asks before something is changed: the host of the menus shows the question. */
export const ask = (question: Question): void =>
  asked.update((last) => ({ turn: (last?.turn ?? 0) + 1, question }))

/** The menu that a key asked for and that nobody has opened yet: of the thing at `at`, with the focus going back to `back`. */
export const summoned = createExternalStore<{ at: Element; back: Element } | null>(null)

/** Opens the menu of what an element leads to, as the right button would, hung from that element; `back` gets the focus once it closes. */
export const summonMenu = (at: Element, back: Element): void => summoned.set({ at, back })
