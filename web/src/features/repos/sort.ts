import type { RepoCardData } from '../overview/types'
import { changeOf, ratesIn } from './history'

export const repoSortKeys = ['health', 'repo', 'runs', 'success', 'duration', 'trend', 'last'] as const
export type RepoSortKey = (typeof repoSortKeys)[number]
export type RepoSort = { key: RepoSortKey; dir: 'asc' | 'desc' }

export const DEFAULT_REPO_SORT: RepoSort = { key: 'last', dir: 'desc' }

const lastAt = (r: RepoCardData): number | null => {
  if (!r.last_run) return null
  const t = Date.parse(r.last_run.created_at)
  return Number.isNaN(t) ? null : t
}

const rank = { failing: 3, warn: 2, unknown: 1, ok: 0 } as const

const valueOf = (key: RepoSortKey, r: RepoCardData): number | null => {
  switch (key) {
    case 'health':
      return rank[r.health]
    case 'duration':
      return r.history?.main.p50_s ?? null
    case 'trend':
      return changeOf(r.history)?.pct ?? null
    case 'runs':
      return r.unread ? null : ratesIn(r.history).of
    case 'success':
      return ratesIn(r.history).passedPct
    case 'last':
      return lastAt(r)
    default:
      return null
  }
}

const byName = (a: RepoCardData, b: RepoCardData): number =>
  a.repo.localeCompare(b.repo, undefined, { sensitivity: 'base' })

const brokeAt = (r: RepoCardData): number => (r.reason?.since ? Date.parse(r.reason.since) : Infinity)

const byUrgency = (a: RepoCardData, b: RepoCardData): number =>
  a.health === 'failing'
    ? brokeAt(a) - brokeAt(b) || byName(a, b)
    : a.health === 'warn'
      ? (b.reason?.runs ?? 0) - (a.reason?.runs ?? 0) || byName(a, b)
      : byName(a, b)

/** The repositories ordered by one column; empty values always come last and ties fall back to the name. In the order of health the one red for longest leads its group, then the one with most failures. */
export const sortRepos = (repos: readonly RepoCardData[], sort: RepoSort): RepoCardData[] => {
  const sign = sort.dir === 'asc' ? 1 : -1
  return repos.toSorted((a, b) => {
    if (sort.key === 'repo') return sign * byName(a, b)
    const x = valueOf(sort.key, a)
    const y = valueOf(sort.key, b)
    if (x === null || y === null) return Number(x === null) - Number(y === null) || byName(a, b)
    return sign * (x - y) || (sort.key === 'health' ? byUrgency(a, b) : byName(a, b))
  })
}

const natural = (key: RepoSortKey): RepoSort['dir'] => (key === 'repo' ? 'asc' : 'desc')

/** The sort after a header press: the active column flips direction, another starts at its natural direction. */
export const toggleRepoSort = (sort: RepoSort, key: RepoSortKey): RepoSort => {
  if (sort.key === key) return { key, dir: sort.dir === 'asc' ? 'desc' : 'asc' }
  return { key, dir: natural(key) }
}

/** A sort as the address keeps it: the column alone, or with the direction when it is not the natural one. */
export const sortParam = ({ key, dir }: RepoSort): string => (dir === natural(key) ? key : `${key}.${dir}`)

/** The sort an address asks for, or the one given when it names no column. */
export const parseRepoSort = (text: string | null, otherwise: RepoSort): RepoSort => {
  const [name, dir] = (text ?? '').split('.')
  const key = repoSortKeys.find((k) => k === name)
  if (!key) return otherwise
  return { key, dir: dir === 'asc' || dir === 'desc' ? dir : natural(key) }
}
