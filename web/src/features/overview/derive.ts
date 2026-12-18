import type { Tone } from '../../ui'
import type { Health, RepoCardData, SparkRun } from './types'

export type HealthFilter = 'all' | Exclude<Health, 'unknown'>

const rank: Record<Health, number> = { failing: 0, warn: 1, unknown: 2, ok: 3 }

export const filterRepos = (repos: RepoCardData[], health: HealthFilter, search: string): RepoCardData[] => {
  const q = search.trim().toLowerCase()
  return repos
    .filter((r) => (health === 'all' || r.health === health) && (!q || r.repo.toLowerCase().includes(q)))
    .toSorted((a, b) => rank[a.health] - rank[b.health] || a.repo.localeCompare(b.repo))
}

export const healthCounts = (repos: RepoCardData[]): Record<HealthFilter, number> => ({
  all: repos.length,
  failing: repos.filter((r) => r.health === 'failing').length,
  warn: repos.filter((r) => r.health === 'warn').length,
  ok: repos.filter((r) => r.health === 'ok').length,
})

export const sparkTone = (conclusion: string): Tone => {
  switch (conclusion) {
    case 'success':
      return 'ok'
    case 'failure':
    case 'timed_out':
      return 'danger'
    case 'cancelled':
    case 'skipped':
      return 'neutral'
    default:
      return 'accent'
  }
}

export const sparkLabel = (p: SparkRun): string => `#${p.run_id}: ${p.conclusion || 'running'}`

export type Totals = {
  running: number
  queued: number
  failed_24h: number
  open_prs: number
  success_rate_7d: number | null
  p50_duration_s: number | null
}

const mean = (xs: number[]): number | null => (xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : null)

const median = (xs: number[]): number | null => {
  if (xs.length === 0) return null
  const s = xs.toSorted((a, b) => a - b)
  const mid = Math.floor((s.length - 1) / 2)
  return s[mid] ?? null
}

const nonNull = (xs: (number | null)[]): number[] => xs.filter((x): x is number => x !== null)

export const totals = (repos: RepoCardData[]): Totals => ({
  running: repos.reduce((n, r) => n + r.running, 0),
  queued: repos.reduce((n, r) => n + r.queued, 0),
  failed_24h: repos.reduce((n, r) => n + r.failed_24h, 0),
  open_prs: repos.reduce((n, r) => n + r.open_prs, 0),
  success_rate_7d: mean(nonNull(repos.map((r) => r.success_rate_7d))),
  p50_duration_s: median(nonNull(repos.map((r) => r.p50_duration_s))),
})
