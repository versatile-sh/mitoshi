import { useMemo, useState } from 'react'
import { useCaughtUp } from '../../app/route'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { searchPrs, stamp } from './derive'
import { needOf, needs, type Need } from './needs'
import type { PrSummary } from './types'

const prSortKeys = ['repo', 'needs', 'opened', 'updated'] as const

export type PrSortKey = (typeof prSortKeys)[number]
export type PrSort = { key: PrSortKey; dir: 'asc' | 'desc' }

/** The order of a list nobody has sorted: what changed last comes first. */
export const LATEST_FIRST: PrSort = { key: 'updated', dir: 'desc' }

const rankOf = (p: PrSummary): number => {
  const need = needOf(p)
  return need ? needs.indexOf(need) : needs.length
}

const openedAt = (p: PrSummary): number => stamp(p.created_at ?? '')

const byLatest = (a: PrSummary, b: PrSummary): number =>
  stamp(b.updated_at) - stamp(a.updated_at) || a.repo.localeCompare(b.repo) || b.number - a.number

const ascending: Record<PrSortKey, (a: PrSummary, b: PrSummary) => number> = {
  repo: (a, b) => a.repo.localeCompare(b.repo),
  needs: (a, b) => rankOf(a) - rankOf(b),
  opened: (a, b) => openedAt(a) - openedAt(b),
  updated: (a, b) => stamp(a.updated_at) - stamp(b.updated_at),
}

/** The pull requests ordered by one column; among equal ones what changed last comes first. */
export const sortPrs = (prs: readonly PrSummary[], { key, dir }: PrSort): PrSummary[] => {
  const sign = dir === 'asc' ? 1 : -1
  return prs.toSorted((a, b) => sign * ascending[key](a, b) || byLatest(a, b))
}

const natural = (key: PrSortKey): PrSort['dir'] => (key === 'updated' ? 'desc' : 'asc')

/** The sort after a press on the head of a column: the active one turns around, another starts in its natural direction. */
export const toggleSort = (sort: PrSort, key: PrSortKey): PrSort => {
  if (sort.key === key) return { key, dir: sort.dir === 'asc' ? 'desc' : 'asc' }
  return { key, dir: natural(key) }
}

const sortParam = ({ key, dir }: PrSort): string => (dir === natural(key) ? key : `${key}.${dir}`)

const readSort = (text: string | null): PrSort => {
  const [name, dir] = (text ?? '').split('.')
  const key = prSortKeys.find((k) => k === name)
  if (!key) return LATEST_FIRST
  return { key, dir: dir === 'asc' || dir === 'desc' ? dir : natural(key) }
}

/** What a list of pull requests is narrowed to and how it is ordered, as the address of its page keeps it. */
export type PrFilter = { needs: Need[]; authors: string[]; search: string; sort: PrSort }

export const noPrFilter = { needs: [], authors: [], search: '' } satisfies Partial<PrFilter>

export const readPrFilter = (q: URLSearchParams): PrFilter => ({
  needs: needs.filter((n) => (q.get('needs') ?? '').split(',').includes(n)),
  authors: (q.get('author') ?? '').split(',').filter(Boolean),
  search: q.get('q') ?? '',
  sort: readSort(q.get('sort')),
})

export const writePrFilter = (q: URLSearchParams, next: Partial<PrFilter>): void => {
  const all = { ...readPrFilter(q), ...next }
  const sort = sortParam(all.sort)
  const kept = {
    needs: needs.filter((n) => all.needs.includes(n)).join(','),
    author: all.authors.join(','),
    q: all.search,
    sort: sort === sortParam(LATEST_FIRST) ? '' : sort,
  }
  for (const [name, value] of Object.entries(kept))
    if (value) q.set(name, value)
    else q.delete(name)
}

/** The filter of the list on this page and the way to change it. The text is held here as well, so typing never waits for the page. */
export const usePrFilter = (): [PrFilter, (next: Partial<PrFilter>) => void] => {
  const [query, change] = usePlaceQuery()
  const read = useMemo(() => readPrFilter(query), [query])
  const caughtUp = useCaughtUp()
  const [search, setSearch] = useState(read.search)
  if (caughtUp && read.search !== search) setSearch(read.search)
  const filter = useMemo(() => ({ ...read, search }), [read, search])
  return [
    filter,
    (next) => {
      if (next.search !== undefined) setSearch(next.search)
      change((q) => writePrFilter(q, { ...next, search: next.search ?? search }))
    },
  ]
}

export const isPrFiltered = (f: PrFilter): boolean =>
  f.needs.length > 0 || f.authors.length > 0 || f.search.trim() !== ''

/** The pull requests that pass the filters, in the order of the list. */
export const listedPrs = (prs: readonly PrSummary[], f: PrFilter): PrSummary[] => {
  const passes = (p: PrSummary): boolean => {
    const need = needOf(p)
    return (
      (f.needs.length === 0 || (need !== null && f.needs.includes(need))) &&
      (f.authors.length === 0 || f.authors.includes(p.author))
    )
  }
  return sortPrs(searchPrs(prs.filter(passes), f.search), f.sort)
}

/** Who opened the pull requests of a list, by name. */
export const authorsOf = (prs: readonly PrSummary[]): string[] =>
  [...new Set(prs.map((p) => p.author))]
    .filter(Boolean)
    .toSorted((a, b) => a.localeCompare(b, undefined, { sensitivity: 'base' }))

/** The one that was opened first; undefined when nobody knows when they were. */
export const oldestOf = (prs: readonly PrSummary[]): PrSummary | undefined =>
  prs.filter((p) => openedAt(p) > 0).toSorted(ascending.opened)[0]
