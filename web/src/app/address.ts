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

const keyOf = (piece: string): string => piece.split('=', 1)[0] ?? ''

const isShared = (piece: string): boolean => {
  const key = keyOf(piece)
  return COMMON.has(key) || key.startsWith(VARIABLE)
}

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
    shared: pieces.filter(isShared).join('&'),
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

/** A place with its query edited; an empty query leaves no question mark behind. */
export const editPlace = (to: string, edit: (q: URLSearchParams) => void): string => {
  const { path, own, shared: said } = cut(to)
  const q = new URLSearchParams(own)
  edit(q)
  return join(path, q.toString(), said)
}

/** The whole address of a place: it keeps what every page has in common, except where `to` says so itself. */
export const addressOf = (to: string): string => {
  const asked = cut(to)
  const said = new Set(asked.shared.split('&').map(keyOf))
  const kept = now()
    .shared.split('&')
    .filter((p) => !said.has(keyOf(p)))
  return join(asked.path, asked.own, ...kept, asked.shared)
}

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

let settle = (): void => {}
let told = { place: '', shared: '' }

const tell = (): void => {
  settle()
  const was = told
  told = { place: place(), shared: shared() }
  if (told.place !== was.place) for (const hear of placeHearers) hear()
  if (told.shared !== was.shared) for (const hear of sharedHearers) hear()
}

const write = (address: string): void => history.replaceState(history.state, '', address)

/** Writes the place anew without telling anybody, for `settleWith`. */
export const rewrite = (to: string): void => write(addressOf(to))

/** Says what is done with each new address before anybody hears of it, and does it with the present one. */
export const settleWith = (fn: () => void): void => {
  settle = fn
  tell()
}

/** Opens a place without loading the app again, as a new entry of the history. */
export const push = (to: string): void => {
  history.pushState(null, '', addressOf(to))
  tell()
}

/** Changes the place on screen without an entry of the history. */
export const replacePlace = (to: string): void => {
  if (to === place()) return
  rewrite(to)
  tell()
}

/** Edits the part of the query every page has in common, without an entry of the history. */
export const replaceShared = (edit: (q: URLSearchParams) => void): void => {
  const { path, own, shared: common } = now()
  const q = new URLSearchParams(common)
  edit(q)
  write(join(path, own, q.toString()))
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
  tell()
}

if (typeof window !== 'undefined') {
  arrive()
  addEventListener('popstate', arrive)
  addEventListener('hashchange', arrive)
}
