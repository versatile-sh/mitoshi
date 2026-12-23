import type { Variables } from '../../app/variables'
import { parseQuery, stringifyQuery, type Term } from './query'
import type { FacetCount } from './types'

/** The parameter of the address that holds the query. */
export const QUERY_PARAM = 'q'

/** The query in an address, `fallback` for one that has none. */
export const queryIn = (search: string, fallback = ''): string =>
  new URLSearchParams(search).get(QUERY_PARAM) ?? fallback

/** The longest query the server takes. */
export const QUERY_LIMIT = 512

const scoped = ['repo', 'workflow'] as const

/** The query with the picked repositories and workflows as terms, so the server counts only them; what the query already says about a field stays as it is, and a query that would be too long goes alone. */
export const scopedQuery = (query: string, v: Variables): string => {
  const said = new Set(parseQuery(query).flatMap((t) => (t.negate ? [] : [t.field])))
  const terms = scoped
    .filter((field) => !said.has(field))
    .flatMap((field) => v[field].map((value): Term => ({ field, value, negate: false })))
  const full = [query, stringifyQuery(terms)].filter(Boolean).join(' ')
  return full.length <= QUERY_LIMIT ? full : query
}

/** Whether the server counted lines the picked repositories or workflows leave out, so its totals are not the ones on screen. */
export const countsOthers = (fields: Record<string, FacetCount[]>, v: Variables): boolean =>
  scoped.some(
    (field) => v[field].length > 0 && (fields[field] ?? []).some((f) => !v[field].includes(f.value)),
  )
