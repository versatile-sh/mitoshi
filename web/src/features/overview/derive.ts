import { duration } from '../../lib/format'
import { ratesOf, type Rates } from '../../lib/rates'
import { median, sum } from '../../lib/stats'
import { isFailedConclusion } from '../../model/conclusion'
import type { Tone } from '../../ui'
import { DEFAULT_REPO_SORT, sortRepos } from '../repos/sort'
import type { Health, RepoCardData, SparkRun } from './types'

export type HealthFilter = 'all' | Exclude<Health, 'unknown'>

export const filterRepos = (repos: RepoCardData[], health: HealthFilter, search: string): RepoCardData[] => {
  const q = search.trim().toLowerCase()
  return sortRepos(
    repos.filter(
      (r) => (health === 'all' || r.health === health) && (!q || r.repo.toLowerCase().includes(q)),
    ),
    DEFAULT_REPO_SORT,
  )
}

export const healthCounts = (repos: RepoCardData[]): Record<HealthFilter, number> => ({
  all: repos.length,
  failing: repos.filter((r) => r.health === 'failing').length,
  warn: repos.filter((r) => r.health === 'warn').length,
  ok: repos.filter((r) => r.health === 'ok').length,
})

export const sparkTone = (conclusion: string): Tone => {
  if (isFailedConclusion(conclusion)) return 'danger'
  switch (conclusion) {
    case 'success':
      return 'ok'
    case 'cancelled':
    case 'skipped':
      return 'neutral'
    default:
      return 'accent'
  }
}

export const sparkLabel = (p: SparkRun): string =>
  `#${p.run_id} · ${p.conclusion || 'running'} · ${duration(p.duration_s)}`

export type Totals = {
  running: number
  queued: number
  failed_24h: number
  open_prs: number
  week: Rates
  p50_duration_s: number | null
}

const weekOf = (repos: readonly RepoCardData[]): Rates => {
  const settled = sum(repos.map((r) => r.settled_7d ?? 0))
  const passed = Math.round(sum(repos.map((r) => ((r.success_rate_7d ?? 0) / 100) * (r.settled_7d ?? 0))))
  return ratesOf(passed, settled - passed)
}

const medianOrNull = (xs: number[]): number | null => (xs.length ? median(xs) : null)

const nonNull = (xs: (number | null)[]): number[] => xs.filter((x): x is number => x !== null)

/** What the followed repositories come to together. The rates of the week are of all their runs, so a busy repository weighs more than a quiet one. */
export const totals = (repos: RepoCardData[]): Totals => ({
  running: repos.reduce((n, r) => n + r.running, 0),
  queued: repos.reduce((n, r) => n + r.queued, 0),
  failed_24h: repos.reduce((n, r) => n + r.failed_24h, 0),
  open_prs: repos.reduce((n, r) => n + r.open_prs, 0),
  week: weekOf(repos),
  p50_duration_s: medianOrNull(nonNull(repos.map((r) => r.p50_duration_s))),
})

const NAMED = 3

const listed = new Intl.ListFormat('en', { style: 'long', type: 'conjunction' })

/** The names of a few repositories, and of many the first ones and how many more. */
export const someOf = (names: readonly string[]): string =>
  listed.format(
    names.length > NAMED ? [...names.slice(0, NAMED - 1), `${names.length - NAMED + 1} more`] : names,
  )
