import { isWithin, MAX_PANES, panesOf, type Node } from '../../lib/board'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { plural } from '../../lib/format'
import { setEditing } from './editing'

const UNDO = 50

/** A board while it is edited: how it is now, how it was before each change, whether the gallery is open, the last thing said aloud, and whether the head of the page had two rows when it began. Without a panel it has no root. */
export type Draft = {
  root: Node | null
  past: readonly (Node | null)[]
  isAdding: boolean
  said: string
  hasTwoRows: boolean
}

/** What to say about a change, from the board after it and the one before it; where one of them has no panel, both are the other. */
export type Says = (after: Node, before: Node) => string

const session = createExternalStore<Draft | null>(null)

export const useDraft = (): Draft | null => useExternalStore(session)

export const draftNow = session.get

export const startEditing = (root: Node | null, hasTwoRows = false): void => {
  session.set({ root, past: [], isAdding: false, said: 'The dashboard can be edited now', hasTwoRows })
  setEditing(true)
}

export const stopEditing = (): void => {
  session.set(null)
  setEditing(false)
}

export const showGallery = (isAdding: boolean): void => session.update((d) => d && { ...d, isAdding })

const refusal = (root: Node): string =>
  panesOf(root).length > MAX_PANES
    ? `A board holds up to ${MAX_PANES} panels`
    : 'There is no room for one more panel there'

const after = (d: Draft, root: Node | null, says?: Says): Draft => {
  if (root !== null && !isWithin(root)) return { ...d, said: refusal(root) }
  const now = root ?? d.root
  const was = d.root ?? root
  const said = now && was ? (says?.(now, was) ?? '') : ''
  return root === d.root ? { ...d, said } : { ...d, root, past: [...d.past, d.root].slice(-UNDO), said }
}

/** Changes the board that is edited and says what became of it. A change that asks for too many panels or splits is refused. */
export const redraft = (next: (root: Node) => Node | null, says?: Says): void =>
  session.update((d) => d && (d.root === null ? d : after(d, next(d.root), says)))

/** Puts a board where the edited one is, also where there is none. */
export const replaceDraft = (next: (root: Node | null) => Node, says?: Says): void =>
  session.update((d) => d && after(d, next(d.root), says))

const undone = (left: number): string =>
  left > 0 ? `Undone, ${plural(left, 'change')} left` : 'Undone, as it was at the start'

export const undoDraft = (): void =>
  session.update((d) => {
    if (!d || d.past.length === 0) return d
    const past = d.past.slice(0, -1)
    return { ...d, root: d.past.at(-1) ?? null, past, said: undone(past.length) }
  })
