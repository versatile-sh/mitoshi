import { fold, isNamed, scoreOf, type Query } from '../../lib/match'
import type { PaletteItem } from '../../ui'
import { line, type Entry } from './entry'

type Fit = { entry: Entry; cost: number; named: boolean }

const byFit = (a: Fit, b: Fit): number => a.cost - b.cost || b.entry.near - a.entry.near

const fitsOf = (entries: Iterable<Entry>, query: Query, loose: boolean): { fits: Fit[]; others: Entry[] } => {
  const fits: Fit[] = []
  const others: Entry[] = []
  for (const entry of entries) {
    const score = scoreOf(query, entry.text, loose)
    if (score === null) others.push(entry)
    else fits.push({ entry, cost: score === 0 ? 0 : score + entry.behind, named: isNamed(query, score) })
  }
  return { fits, others }
}

const namedFirst = (fits: Fit[]): Fit[] => {
  const named = fits.filter((fit) => fit.named)
  return named.length > 0 ? named : fits
}

/** The same action on many things takes no more rows than this, so that it never hides what else has that name. */
const SAME_ACTION = 3

const withoutCrowds = (entries: readonly Entry[], most: number): Entry[] => {
  const seen = new Map<string, number>()
  const isOver = ({ item: { kind, label, disabled } }: Entry, limit: number): boolean => {
    if (kind !== 'Action') return false
    const name = `${String(disabled)}:${label}`
    const before = seen.get(name) ?? 0
    seen.set(name, before + 1)
    return before >= limit
  }
  const possible = entries.filter((entry) => !entry.item.disabled && !isOver(entry, SAME_ACTION))
  const impossible = entries.filter((entry) => entry.item.disabled && !isOver(entry, 1))
  return [...possible.slice(0, Math.max(0, most - impossible.length)), ...impossible]
}

/** The entries that have every word of a query: the closest first, then the nearest to the person, then in the order given.
 * Words about a thing find it only where nothing has them itself. Where none has them at all, and the query is not `strict`, the letters of a word may be anywhere, so that a slip still finds something.
 * An action that is not possible here comes once, after everything else. */
export const rank = (entries: Iterable<Entry>, query: Query, most: number, strict = false): Entry[] => {
  const { fits, others } = fitsOf(entries, query, false)
  const found = fits.length > 0 || strict ? fits : fitsOf(others, query, true).fits
  return withoutCrowds(
    namedFirst(found)
      .toSorted(byFit)
      .map((fit) => fit.entry),
    most,
  )
}

const PARTS_WORDS = /[\s,;:()]/

const wordAround = (text: string, at: number, size: number): string => {
  let start = at
  let end = at + size
  while (start > 0 && !PARTS_WORDS.test(text.charAt(start - 1))) start -= 1
  while (end < text.length && !PARTS_WORDS.test(text.charAt(end))) end += 1
  return text.slice(start, end).replace(/\.$/, '')
}

const reasonFor = (word: string, { names, texts }: Entry['unseen']): string | null => {
  const name = names.find((n) => fold(n).includes(word))
  if (name !== undefined) return name
  const text = texts.find((t) => fold(t).includes(word))
  return text === undefined ? null : wordAround(text, fold(text).indexOf(word), word.length)
}

/** The row of a result with why it was found, where what it shows does not say it: the person of a run, the other name of an action, a word about a page. */
export const explained = ({ words }: Query, { item, unseen }: Entry): PaletteItem => {
  const shown = fold([item.label, item.detail, item.kind].join('\n'))
  const why = words.flatMap((word) => (shown.includes(word) ? [] : (reasonFor(word, unseen) ?? [])))
  return why.length === 0 ? item : { ...item, detail: line(item.detail, ...new Set(why)) }
}
