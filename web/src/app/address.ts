import { isRecord } from '../lib/record'
import { editsSince, keepEdit } from './edits'

/** What an address says: the page, its own part of the query, such as the tab and the open job, and the part every page has in common. */
type Parts = { path: string; own: string; shared: string }

const COMMON: ReadonlySet<string> = new Set([
  'range',
  'from',
  'to',
  'refresh',
  'compare',
  'demo',
  'e2e',
  'sync',
  'scan',
])
const VARIABLE = 'var-'

/** The name a filter has in the address, such as `var-repo`. */
export const filterKey = (name: string): string => `${VARIABLE}${name}`

const keyOf = (piece: string): string => piece.split('=', 1)[0] ?? ''

const isShared = (piece: string): boolean => {
  const key = keyOf(piece)
  return COMMON.has(key) || key.startsWith(VARIABLE)
}

/** A query as people read it, with the slash in the name of a repository or a branch. */
export const readable = (query: string): string => query.replaceAll('%2F', '/')

const cut = (address: string): Parts => {
  const at = address.indexOf('?')
  if (at === -1) return { path: address, own: '', shared: '' }
  const pieces = address
    .slice(at + 1)
    .split('&')
    .filter(Boolean)
  return {
    path: address.slice(0, at),
    own: pieces.filter((p) => !isShared(p)).join('&'),
    shared: readable(pieces.filter(isShared).join('&')),
  }
}

const join = (path: string, ...queries: string[]): string => {
  const query = queries.filter(Boolean).join('&')
  return query ? `${path}?${query}` : path
}

let bar = ''
let held: Parts = { path: '/', own: '', shared: '' }

const now = (): Parts => {
  const text = `${location.pathname}${location.search}`
  if (text !== bar) {
    bar = text
    held = cut(text)
  }
  return held
}

/** The page on screen and what it shows, such as `/run/acme/web/12/1?tab=jobs`, without what every page has in common. */
export const place = (): string => join(now().path, now().own)

/** The part of the query every page has in common, as `?range=7d&var-branch=main`: the time range, the filters of the top bar and how sample data is shown. */
export const shared = (): string => join('', now().shared)

/** An address without the part every page has in common. */
export const placeOf = (address: string): string => {
  const { path, own } = cut(address)
  return join(path, own)
}

/** The path of a place, such as `/run/acme/web/12/1`. */
export const pathOf = (to: string): string => cut(to).path

/** The query of a place, to read. */
export const queryOf = (to: string): URLSearchParams => new URLSearchParams(cut(to).own)

/** What an address says itself of the part every page has in common, to read. */
export const sharedOf = (to: string): URLSearchParams => new URLSearchParams(cut(to).shared)

/** A place with its query edited; an empty query leaves no question mark behind. */
export const editPlace = (to: string, edit: (q: URLSearchParams) => void): string => {
  const { path, own, shared: said } = cut(to)
  const q = new URLSearchParams(own)
  edit(q)
  return join(path, q.toString(), said)
}

/** A place that says `query`, some of the part every page has in common, itself. */
export const saying = (to: string, query: string): string => {
  const { path, own, shared: said } = cut(to)
  return join(path, own, said, readable(query))
}

const keysOf = (query: string): Set<string> => new Set(query.split('&').map(keyOf))

/** The whole address of a place: it keeps what every page has in common, except where `to` says so itself. The way into the sample data leaves the filters behind, which name other repositories. */
export const addressOf = (to: string): string => {
  const asked = cut(to)
  const said = keysOf(asked.shared)
  const { shared: common } = now()
  const enters = said.has('demo') && !keysOf(common).has('demo')
  const kept = common.split('&').filter((p) => !said.has(keyOf(p)) && !(enters && p.startsWith(VARIABLE)))
  return join(asked.path, asked.own, ...kept, asked.shared)
}

const sorted = (query: string): string => query.split('&').toSorted().join('&')

/** Whether a place is the one on screen, with all it says itself of what every page has in common. */
export const isHere = (to: string): boolean =>
  placeOf(to) === place() && sorted(cut(addressOf(to)).shared) === sorted(now().shared)

/** The link to a place, to copy or to send. */
export const linkTo = (to: string): string => `${location.origin}${addressOf(to)}`

const placeHearers = new Set<() => void>()
const sharedHearers = new Set<() => void>()

const hearing = (hearers: Set<() => void>) => (hear: () => void) => {
  hearers.add(hear)
  return () => {
    hearers.delete(hear)
  }
}

/** Calls `hear` at each change of the place, in the same event for everybody and in the order they asked. Returns how to stop. */
export const onPlace = hearing(placeHearers)

/** Calls `hear` at each change of the part every page has in common. Returns how to stop. */
export const onShared = hearing(sharedHearers)

/** Puts a new address in order; `changed` are the keys of the common part that have another value since the place was opened, so that it can drop what was chosen for the value before. */
type Settle = (changed: ReadonlySet<string>) => void

let settle: Settle | null = null
let told = { place: '', shared: '' }
const changed = new Set<string>()

const tell = (): void => {
  if (settle) {
    settle(changed)
    changed.clear()
  }
  const was = told
  told = { place: place(), shared: shared() }
  if (told.place !== was.place) for (const hear of placeHearers) hear()
  if (told.shared !== was.shared) for (const hear of sharedHearers) hear()
}

const write = (address: string): void => history.replaceState(history.state, '', address)

/** Writes the place anew without telling anybody, for `settleWith`. */
export const rewrite = (to: string): void => write(addressOf(to))

/** Says what is done with each new address before anybody hears of it, and does it with the present one. */
export const settleWith = (fn: Settle): void => {
  settle = fn
  tell()
}

const time = (): number => performance.timeOrigin + performance.now()

const noted = (): Record<string, unknown> => (isRecord(history.state) ? history.state : {})

/** Notes in the entry of the history on screen that it says what holds at that time. */
const mark = (since: number, address?: string): void =>
  history.replaceState({ ...noted(), since }, '', address)

const markedAt = (): number => {
  if (history.state === null) return Infinity
  const { since } = noted()
  return typeof since === 'number' ? since : 0
}

const under = (query: string, key: string): string =>
  query
    .split('&')
    .filter((p) => keyOf(p) === key)
    .join('&')

/** Gives an entry of the history what the reader set or cleared since it was on screen, so a filter is the same on every page, also on the way back. A new entry, such as a pasted link, says itself what holds. */
const catchUp = (): void => {
  const { path, own, shared: common } = now()
  const newer = new Map(editsSince(markedAt()).filter(([key, said]) => said !== under(common, key)))
  const kept = common.split('&').filter((p) => !newer.has(keyOf(p)))
  mark(time(), newer.size > 0 ? join(path, own, ...kept, ...newer.values()) : undefined)
  for (const key of newer.keys()) changed.add(key)
}

/** Opens a place without loading the app again, as a new entry of the history; one of the same place with another filter keeps its scroll. */
export const push = (to: string): void => {
  const state = placeOf(to) === place() ? noted() : {}
  history.pushState({ ...state, since: time() }, '', addressOf(to))
  tell()
}

/** Changes the place on screen without an entry of the history. */
export const replacePlace = (to: string): void => {
  if (isHere(to)) return
  rewrite(to)
  tell()
}

/** Edits the part of the query every page has in common, for this page and every other one, without an entry of the history. */
export const replaceShared = (edit: (q: URLSearchParams) => void): void => {
  const { path, own, shared: common } = now()
  const q = new URLSearchParams(common)
  const before = readable(q.toString())
  edit(q)
  const next = readable(q.toString())
  const at = time()
  for (const key of new Set(`${before}&${next}`.split('&').map(keyOf))) {
    const said = under(next, key)
    if (said === under(before, key)) continue
    changed.add(key)
    keepEdit(key, said, at)
  }
  mark(at, join(path, own, next))
  tell()
}

const BEFORE = /^#[/\\]+/
const SAMPLE = /\bdemo=?&run=(?=(?:live|small)\b)/
const LOGS = /^\/(?:r\/[^/]+\/[^/]+\/)?logs\b/

/** Writes an address from before, `/?range=7d#/runs?status=failed`, the way it is written now.
 * The panel open large and the words of the log search stood before the hash too, the words on every page opened after the search: only the logs take them along. */
const renew = (): void => {
  if (!location.hash.startsWith('#/')) return
  const page = cut(location.hash.replace(BEFORE, '/').replaceAll('#', '%23'))
  const rest = cut(location.search.replace(SAMPLE, 'demo='))
  const along = LOGS.test(page.path) ? ['viewPanel', 'q'] : ['viewPanel']
  const left = rest.own.split('&').filter((p) => along.includes(keyOf(p)))
  write(join(page.path, page.own, ...left, rest.shared, page.shared))
}

const arrive = (): void => {
  renew()
  catchUp()
  tell()
}

if (typeof window !== 'undefined') {
  arrive()
  addEventListener('popstate', arrive)
  addEventListener('hashchange', arrive)
}
