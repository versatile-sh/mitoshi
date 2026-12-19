import { readStored, writeStored } from '../../app/persist'
import { isRange, writeTimeRange, type TimeRange } from '../../app/range'
import { variableKeys, writeVariable, type VarKey, type Variables } from '../../app/variables'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { isPlainRecord } from '../../lib/record'

export const VIEWS_KEY = 'mitoshi-views'
export const MAX_VIEWS = 20
export const MAX_NAME = 40

export type SavedView = {
  name: string
  time: TimeRange
  vars: Partial<Record<VarKey, string[]>>
}

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string' && x !== '') : []

const readTime = (v: unknown): TimeRange | null => {
  if (!isPlainRecord(v)) return null
  if (v['kind'] === 'preset' && isRange(v['preset'])) return { kind: 'preset', preset: v['preset'] }
  const from = v['from']
  const to = v['to']
  if (
    v['kind'] === 'custom' &&
    typeof from === 'string' &&
    typeof to === 'string' &&
    Date.parse(from) < Date.parse(to)
  )
    return { kind: 'custom', from, to }
  return null
}

const readView = (v: unknown): SavedView | null => {
  if (!isPlainRecord(v) || typeof v['name'] !== 'string') return null
  const name = v['name'].trim()
  const time = readTime(v['time'])
  if (name === '' || name.length > MAX_NAME || time === null) return null
  const raw = isPlainRecord(v['vars']) ? v['vars'] : {}
  const vars: SavedView['vars'] = {}
  for (const k of variableKeys) {
    const values = strings(raw[k])
    if (values.length > 0) vars[k] = values
  }
  return { name, time, vars }
}

/** The views in a stored string, dropping anything malformed, duplicated by name, or past the cap. */
export const parseViews = (raw: string | null): SavedView[] => {
  if (!raw) return []
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return []
  }
  if (!Array.isArray(parsed)) return []
  const seen = new Set<string>()
  const out: SavedView[] = []
  for (const item of parsed) {
    const view = readView(item)
    if (view === null || seen.has(view.name.toLowerCase())) continue
    seen.add(view.name.toLowerCase())
    out.push(view)
    if (out.length === MAX_VIEWS) break
  }
  return out
}

/** Why a name cannot be used, or null when it can: 1 to 40 characters, unique ignoring case, room left under the cap. */
export const nameProblem = (name: string, views: SavedView[]): string | null => {
  const n = name.trim()
  if (n === '') return 'Give the view a name.'
  if (n.length > MAX_NAME) return `Use at most ${MAX_NAME} characters.`
  if (views.some((v) => v.name.toLowerCase() === n.toLowerCase())) return 'A view with this name exists.'
  if (views.length >= MAX_VIEWS) return `Keep at most ${MAX_VIEWS} views: delete one first.`
  return null
}

/** The filters in `keys` and the time range as a view; the repository belongs to the open scope, so callers leave it out of `keys` there. */
export const captureView = (
  name: string,
  vars: Variables,
  time: TimeRange,
  keys: readonly VarKey[],
): SavedView => {
  const picked: SavedView['vars'] = {}
  for (const k of keys) if (vars[k].length > 0) picked[k] = [...vars[k]]
  return { name: name.trim(), time, vars: picked }
}

/** Writes a view into a query: every filter in `keys` is replaced by the view's, the time range follows the view. */
export const applyView = (q: URLSearchParams, view: SavedView, keys: readonly VarKey[]): void => {
  for (const k of keys) writeVariable(q, k, view.vars[k] ?? [])
  writeTimeRange(q, view.time)
}

/** A short line for a view in its list: how many filters it sets and its range. */
export const viewDetail = (view: SavedView): string => {
  const n = variableKeys.filter((k) => (view.vars[k]?.length ?? 0) > 0).length
  const range = view.time.kind === 'preset' ? view.time.preset : 'custom range'
  return `${n === 0 ? 'No filters' : n === 1 ? '1 filter' : `${n} filters`} · ${range}`
}

const store = createExternalStore<SavedView[]>(parseViews(readStored(VIEWS_KEY)))

const persist = (views: SavedView[]): void => {
  store.set(views)
  writeStored(VIEWS_KEY, views.length === 0 ? null : JSON.stringify(views))
}

/** The saved views of this browser, newest last. */
export const useSavedViews = (): SavedView[] => useExternalStore(store)

/** Saves a view; returns why it could not be saved, or null. */
export const saveView = (view: SavedView): string | null => {
  const problem = nameProblem(view.name, store.get())
  if (problem !== null) return problem
  persist([...store.get(), view])
  return null
}

export const deleteView = (name: string): void => persist(store.get().filter((v) => v.name !== name))
