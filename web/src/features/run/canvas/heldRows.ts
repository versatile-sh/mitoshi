import { statusLook } from '../../../ui'
import { groupLook } from '../derive'
import { endOfGroup, type Entry } from '../timeline'
import { boxPath, type Plot } from './ink'
import { wordsAt, type Words } from './sight'

/** How much a row says: what its height has room for; an open matrix in low rows says its name once, beside its jobs. `two` puts the notes on a line of their own, in every row or in none. */
export type Said = { words: Words | 'block'; two: boolean }

/** The rows of a timeline that are elements of the page, by their places from the top. */
export type Held = readonly number[]

/** The colours of the states a row can have. */
export const MARKS = ['ok', 'warn', 'danger', 'neutral', 'accent', 'queued'] as const

const BLOCK_NAME = 12

const TWO_LINES = 44

const MOST = 80

const BEYOND = 8

const EACH = 24

const MARK = 8

const PHONE_MARK = 4

const DOT = 6

const NESTED = 12

const upTo = (count: number): number[] => Array.from({ length: count }, (_, i) => i)

/** What a large run shows before the stage knows its room. */
export const FIRST_ROWS: Held = upTo(EACH)

/** Whether all rows of a run stay elements whatever is in sight: up to 80 of them, where the search of the browser then finds every name. */
export const isWhole = (count: number): boolean => count <= MOST

/** What each row says at a height of the plain ones. The higher row of a folded matrix may say more than low ones, but not in larger letters; where the names stand above the bars all rows say as much. */
export const saidOf = (
  entries: readonly Entry[],
  tops: readonly number[],
  row: number,
  stacked: boolean,
): Said[] => {
  const plain = wordsAt(row, stacked)
  const two = !stacked && row >= TWO_LINES
  const high = (from: number, to: number): number => ((tops[to] ?? 0) - (tops[from] ?? 0)) * row
  return entries.map((e, i) => {
    if (e.type !== 'group') return { words: plain, two }
    if (e.open && plain === 'mark' && !stacked && high(i, endOfGroup(entries, i)) >= BLOCK_NAME)
      return { words: 'block', two: false }
    const own = wordsAt(high(i, i + 1), stacked)
    if (e.open || stacked || (own === 'all' && plain === 'line')) return { words: plain, two }
    return { words: own, two }
  })
}

/** The rows a large run needs as elements: those in sight and a few beyond as long as they have words, and the one under the pointer. */
export const wantedRows = (
  said: readonly Said[],
  seen: { first: number; last: number },
  pointed: number | null,
): number[] => {
  const rows: number[] = []
  const last = Math.min(said.length - 1, seen.last + BEYOND)
  for (let i = Math.max(0, seen.first - BEYOND); i <= last; i++)
    if (i === pointed || said[i]?.words !== 'mark') rows.push(i)
  return rows
}

/** One frame on the way to the wanted rows: what is not wanted any more goes, and of what is new a part comes, the middle first. The same rows when nothing changes. */
export const nextHeld = (held: Held, wanted: readonly number[]): Held => {
  const has = new Set(held)
  const fresh = wanted.filter((i) => !has.has(i))
  if (fresh.length === 0 && wanted.length === held.length) return held
  if (fresh.length <= EACH) return wanted
  const middle = wanted[wanted.length >> 1] ?? 0
  const near = fresh.toSorted((a, b) => Math.abs(a - middle) - Math.abs(b - middle)).slice(0, EACH)
  const now = new Set([...held, ...near])
  return wanted.filter((i) => now.has(i))
}

/** The rows to draw as elements: all of a usual run; of a large one those that are held, and those that stay wherever the reader looks. */
export const rowsToDraw = (count: number, held: Held, always: readonly number[]): Held =>
  isWhole(count)
    ? upTo(count)
    : [...new Set([...held, ...always])].filter((i) => i >= 0 && i < count).toSorted((a, b) => a - b)

const toneOf = (e: Entry): string | null => {
  if (e.type === 'step') return null
  const { status, conclusion } = e.type === 'group' ? groupLook(e.lane.jobs) : e.job
  return statusLook(status, conclusion).tone
}

/** The states of the rows from `first` to `last` that do not say theirs, too low for it or no element yet, as one path for each colour. */
export const markPaths = (
  entries: readonly Entry[],
  tops: readonly number[],
  said: readonly Said[],
  { first, last, isHeld }: { first: number; last: number; isHeld: (row: number) => boolean },
  { row, dot }: Pick<Plot, 'row' | 'dot'>,
  stacked: boolean,
): ReadonlyMap<string, string> => {
  const paths = new Map<string, string>()
  const snap = (n: number): number => Math.round(n / dot) * dot
  for (let i = first; i < last; i++) {
    const entry = entries[i]
    const words = said[i]?.words
    const low = words === 'mark' || words === 'block'
    const tone = entry && (low || !isHeld(i)) ? toneOf(entry) : null
    if (!entry || tone === null) continue
    const top = snap((tops[i] ?? 0) * row)
    const high = snap((tops[i + 1] ?? 0) * row) - top
    const x = entry.type === 'job' && entry.nested && !stacked ? NESTED : 0
    const box = low
      ? boxPath(x, top, stacked ? PHONE_MARK : MARK, Math.max(dot, high - 1))
      : boxPath(x + 1, snap(top + (high - DOT) / 2), DOT, DOT)
    paths.set(tone, `${paths.get(tone) ?? ''}${box}`)
  }
  return paths
}
