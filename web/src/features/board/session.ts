import { readStored, writeStored } from '../../app/persist'
import { isAlike, isWithin, MAX_PANES, panesOf, readBoard, type Node } from '../../lib/board'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { plural } from '../../lib/format'
import { own } from '../../lib/own'
import { isRecord } from '../../lib/record'
import { setEditing } from './editing'
import { isFigure } from './known'

const KEY = 'mitoshi-board-drafts'
const UNDO = 50

/** A dashboard while it is edited: its name, how it was when that began and how it is now, how it was before each change, whether the gallery is open, the last thing said aloud, and whether the head of the page had two rows when it began.
 * Without a panel it has no root. One that was never saved knows which one was open `before` it, and one that everybody sees which `version` it began from. */
export type Draft = {
  name: string
  from: Node | null
  root: Node | null
  before?: string
  version?: number
  past: readonly (Node | null)[]
  isAdding: boolean
  said: string
  hasTwoRows: boolean
}

/** The drafts by the id of their dashboard. */
export type Drafts = Readonly<Record<string, Draft>>

/** What an editing starts from; `hasTwoRows` keeps the head of the page as high as it is. */
export type Start = Pick<Draft, 'name' | 'root' | 'before' | 'version'> & { hasTwoRows?: boolean }

/** What to say about a change, from the board after it and the one before it; where one of them has no panel, both are the other. */
export type Says = (after: Node, before: Node) => string

type Kept = Pick<Draft, 'name' | 'from' | 'root' | 'before' | 'version'>

const draftOf = (kept: Kept, said: string): Draft => ({
  ...kept,
  past: [],
  isAdding: false,
  said,
  hasTwoRows: false,
})

/** The drafts a stored value stands for, each as it was left. */
export const readDrafts = (v: unknown): Drafts => {
  if (!isRecord(v)) return {}
  return Object.fromEntries(
    Object.entries(v).flatMap(([id, one]) => {
      if (!isRecord(one) || typeof one['name'] !== 'string') return []
      const { name, before, version } = one
      const kept = {
        name,
        from: readBoard(one['from']),
        root: readBoard(one['root']),
        ...(typeof before === 'string' ? { before } : {}),
        ...(typeof version === 'number' ? { version } : {}),
      }
      return [[id, draftOf(kept, `Your changes to ${name} are here, and not saved yet`)] as const]
    }),
  )
}

const stored = (): Record<string, unknown> => {
  try {
    const v: unknown = JSON.parse(readStored(KEY) ?? 'null')
    return isRecord(v) ? v : {}
  } catch {
    return {}
  }
}

const drafts = createExternalStore<Drafts>(readDrafts(stored()))
let onScreen: string | null = null

/** Whether something would be lost with a draft. */
export const isChanged = ({ from, root }: Draft): boolean =>
  root !== from && !(root !== null && from !== null && isAlike(root, from, isFigure))

const keptOf = ({ name, from, root, before, version }: Draft) => ({ name, from, root, before, version })

const keep = (id: string, d: Draft | undefined): void => {
  const { [id]: _was, ...others } = stored()
  const next = d && (d.before !== undefined || isChanged(d)) ? { ...others, [id]: keptOf(d) } : others
  writeStored(KEY, Object.keys(next).length > 0 ? JSON.stringify(next) : null)
}

/** The draft of the dashboard on screen. */
export const draftNow = (): Draft | null => (onScreen === null ? null : (own(drafts.get(), onScreen) ?? null))

const put = (id: string, d: Draft | undefined): void => {
  const was = own(drafts.get(), id)
  if (was === d) return
  const { [id]: _was, ...others } = drafts.get()
  drafts.set(d ? { ...drafts.get(), [id]: d } : others)
  if (was?.root !== d?.root || was?.name !== d?.name || was?.version !== d?.version) keep(id, d)
  setEditing(draftNow() !== null)
}

const edit = (change: (d: Draft) => Draft): void => {
  const was = draftNow()
  if (onScreen !== null && was) put(onScreen, change(was))
}

export const useDrafts = (): Drafts => useExternalStore(drafts)

/** Says which dashboard is on screen, for everything below that names none; null when none is. */
export const showBoard = (id: string | null): void => {
  onScreen = id
  setEditing(draftNow() !== null)
}

/** Starts to edit a dashboard. What changes is kept on this device until it is saved or given up, so nothing is lost with the page. */
export const startEditing = (id: string, { hasTwoRows = false, ...start }: Start): void => {
  const forAll = start.version === undefined ? '' : ', and everybody sees what you save'
  put(id, {
    ...draftOf({ ...start, from: start.root }, `${start.name} can be edited now${forAll}`),
    hasTwoRows,
  })
}

/** Ends the editing of a dashboard, and with it what was not saved. */
export const stopEditing = (id: string): void => put(id, undefined)

/** Gives a draft another name, and the `version` that the server has since then. */
export const renameDraft = (id: string, name: string, version?: number): void => {
  const was = own(drafts.get(), id)
  if (was) put(id, { ...was, name, ...(version === undefined ? {} : { version }) })
}

export const showGallery = (isAdding: boolean): void => edit((d) => ({ ...d, isAdding }))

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
  edit((d) => (d.root === null ? d : after(d, next(d.root), says)))

/** Puts a board where the edited one is, also where there is none. */
export const replaceDraft = (next: (root: Node | null) => Node, says?: Says): void =>
  edit((d) => after(d, next(d.root), says))

const undone = (left: number): string =>
  left > 0 ? `Undone, ${plural(left, 'change')} left` : 'Undone, as it was at the start'

export const undoDraft = (): void =>
  edit((d) => {
    if (d.past.length === 0) return d
    const past = d.past.slice(0, -1)
    return { ...d, root: d.past.at(-1) ?? null, past, said: undone(past.length) }
  })
