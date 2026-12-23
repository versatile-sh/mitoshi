import { useAppSelector } from '../../app/hooks'
import { readStored, writeStored } from '../../app/persist'
import { href, useRouteFact } from '../../app/route'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { isRecord } from '../../lib/record'

const KEY = 'mitoshi-board-open'

/** The id of the dashboard that everybody has. A person who changed it keeps their own version under this id. */
export const STANDARD = 'default'

/** Its name, which is that of the tab as well. */
export const STANDARD_NAME = 'Dashboard'

export type Named = { id: string; name: string }

export const MAX_NAME = 60

/** What somebody typed, or an address said, as the name of a dashboard: one line, not longer than a name may be. */
export const cleanName = (text: string): string =>
  text
    .replaceAll(/\p{Bidi_Control}+/gu, '')
    .replaceAll(/[\p{Cc}\s]+/gu, ' ')
    .trim()
    .slice(0, MAX_NAME)
    .trimEnd()

/** Whether a text can be the id of a dashboard at all, which an address may not say. */
export const isBoardId = (id: string): boolean => /^[a-z0-9][a-z0-9_-]{0,47}$/.test(id)

const SHARED = 'shared.'

/** The id that a dashboard everybody on the server sees has here, where those of a person never have a dot. */
export const asShared = (id: string): string => `${SHARED}${id}`

/** Its id on the server; null for a dashboard of a person. */
export const sharedIdOf = (id: string): string | null =>
  id.startsWith(SHARED) ? id.slice(SHARED.length) : null

const LINKED = 'link.'

/** A dashboard that stands in an address with its whole layout, so that nobody has to store it for its reader. */
export type Linked = { layout: string; name: string }

/** The id that such a dashboard has here. */
export const asLinked = ({ layout, name }: Linked): string => `${LINKED}${layout}/${name}`

/** The layout and the name in such an id; null for every other dashboard. */
export const linkedOf = (id: string): Linked | null => {
  if (!id.startsWith(LINKED)) return null
  const [layout = '', ...name] = id.slice(LINKED.length).split('/')
  return { layout, name: name.join('/') }
}

/** The id under which this browser remembers how a dashboard looks here. All that came with a link share one, so that they do not pile up. */
export const keptAs = (id: string): string => (id.startsWith(LINKED) ? LINKED : id)

/** The dashboard that this browser had open last; one that is not among the saved ones of its reader has its name with it. */
export type Last = { id: string; name?: string }

/** The memory a stored text stands for. */
export const readLast = (text: string | null): Last | null => {
  try {
    const v: unknown = JSON.parse(text ?? 'null')
    if (!isRecord(v) || typeof v['id'] !== 'string') return null
    return { id: v['id'], ...(typeof v['name'] === 'string' ? { name: v['name'] } : {}) }
  } catch {
    return null
  }
}

const last = createExternalStore<Last | null>(readLast(readStored(KEY)))

/** Makes a dashboard the one that comes back. */
export const rememberOpen = (next: Last): void => {
  const was = last.get()
  if (was?.id === next.id && was.name === next.name) return
  last.set(next)
  writeStored(KEY, JSON.stringify(next))
}

const isNamed = (v: unknown): v is Named =>
  isRecord(v) && typeof v['id'] === 'string' && typeof v['name'] === 'string'

const standard: Named = { id: STANDARD, name: STANDARD_NAME }
const UNTITLED = 'From a link'

/** The dashboard to show, from the saved ones, the one an address asks for and the one that was open last. Without a wish it is one that is there. */
export const boardToOpen = (stored: unknown, asked: string | undefined, before: Last | null): Named => {
  const list = isRecord(stored) && Array.isArray(stored['list']) ? stored['list'].filter(isNamed) : []
  const named = (id: unknown): Named | undefined => {
    if (id === STANDARD) return standard
    const saved = list.find((b) => b.id === id)
    if (saved) return { id: saved.id, name: saved.name }
    return before?.name !== undefined && before.id === id ? { id: before.id, name: before.name } : undefined
  }
  if (asked !== undefined) return named(asked) ?? { id: asked, name: STANDARD_NAME }
  return named(before?.id) ?? named(isRecord(stored) ? stored['open'] : undefined) ?? standard
}

/** The dashboard that is open or comes back, and whether the address names it. It needs none of the code of a board, so the tab has its name from the start. */
export const useOpenBoard = (): Named & { isAsked: boolean } => {
  const asked = useRouteFact((r) => (r.name === 'overview' ? r.board : undefined))
  const layout = useRouteFact((r) => (r.name === 'overview' ? r.layout : undefined))
  const title = useRouteFact((r) => (r.name === 'overview' ? r.title : undefined))
  const stored = useAppSelector((s) => s.workspace.prefs.boards)
  const before = useExternalStore(last)
  if (layout !== undefined) {
    const name = cleanName(title ?? '')
    return { id: asLinked({ layout, name }), name: name || UNTITLED, isAsked: true }
  }
  return { ...boardToOpen(stored, asked, before), isAsked: asked !== undefined }
}

/** The place of a dashboard. An address that names none opens the one that was open last. */
export const boardPlace = (id: string): string => {
  const linked = linkedOf(id)
  return href({
    name: 'overview',
    tab: 'dashboard',
    ...(linked ? { layout: linked.layout, title: linked.name } : { board: id }),
  })
}
