import { scoreOf, type Query } from '../../lib/match'
import type { Entry } from './entry'

type Fit = { entry: Entry; cost: number }

const byFit = (a: Fit, b: Fit): number => a.cost - b.cost || b.entry.near - a.entry.near

const fitsOf = (entries: Iterable<Entry>, query: Query, loose: boolean): { fits: Fit[]; others: Entry[] } => {
  const fits: Fit[] = []
  const others: Entry[] = []
  for (const entry of entries) {
    const cost = scoreOf(query, entry.text, loose)
    if (cost === null) others.push(entry)
    else fits.push({ entry, cost: cost === 0 ? 0 : cost + (entry.behind ?? 0) })
  }
  return { fits, others }
}

/** The same action on many things takes no more rows than this, so that it never hides what else has that name. */
const SAME_ACTION = 3

const withoutCrowds = (entries: readonly Entry[]): Entry[] => {
  const seen = new Map<string, number>()
  return entries.filter(({ item: { kind, label } }) => {
    if (kind !== 'Action') return true
    const before = seen.get(label) ?? 0
    seen.set(label, before + 1)
    return before < SAME_ACTION
  })
}

/** The entries that have every word of a query: the closest first, then the nearest to the person, then in the order given.
 * Where none has them, and the query is not `strict`, the letters of a word may be anywhere, so that a slip still finds something. */
export const rank = (entries: Iterable<Entry>, query: Query, most: number, strict = false): Entry[] => {
  const { fits, others } = fitsOf(entries, query, false)
  const found = fits.length > 0 || strict ? fits : fitsOf(others, query, true).fits
  return withoutCrowds(found.toSorted(byFit).map((fit) => fit.entry)).slice(0, most)
}
