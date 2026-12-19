import type { RepoCardData } from '../overview/types'

export type RepoSortKey = 'repo' | 'runs' | 'success' | 'p50' | 'prs' | 'last'
export type RepoSort = { key: RepoSortKey; dir: 'asc' | 'desc' }

export const DEFAULT_REPO_SORT: RepoSort = { key: 'last', dir: 'desc' }

const lastAt = (r: RepoCardData): number | null => {
  if (!r.last_run) return null
  const t = Date.parse(r.last_run.created_at)
  return Number.isNaN(t) ? null : t
}

const valueOf = (key: RepoSortKey, r: RepoCardData): number | null => {
  switch (key) {
    case 'runs':
      return r.runs ?? r.sparkline.length
    case 'success':
      return r.success_rate_7d
    case 'p50':
      return r.p50_duration_s
    case 'prs':
      return r.open_prs
    case 'last':
      return lastAt(r)
    default:
      return null
  }
}

const byName = (a: RepoCardData, b: RepoCardData): number =>
  a.repo.localeCompare(b.repo, undefined, { sensitivity: 'base' })

/** The repositories ordered by one column; empty values always come last and ties fall back to the name. */
export const sortRepos = (repos: readonly RepoCardData[], sort: RepoSort): RepoCardData[] => {
  const sign = sort.dir === 'asc' ? 1 : -1
  return repos.toSorted((a, b) => {
    if (sort.key === 'repo') return sign * byName(a, b)
    const x = valueOf(sort.key, a)
    const y = valueOf(sort.key, b)
    if (x === null || y === null) return Number(x === null) - Number(y === null) || byName(a, b)
    return sign * (x - y) || byName(a, b)
  })
}

/** The sort after a header press: the active column flips direction, another starts at its natural direction. */
export const toggleRepoSort = (sort: RepoSort, key: RepoSortKey): RepoSort => {
  if (sort.key === key) return { key, dir: sort.dir === 'asc' ? 'desc' : 'asc' }
  return { key, dir: key === 'repo' ? 'asc' : 'desc' }
}
