import type { RepoCardData } from '../features/overview/types'
import type { RunSummary } from '../model/types'
import type { Tone } from '../ui'
import type { NavId } from './nav'

export type NavCount = { value: number; tone: Tone; label: string }

export type NavCounts = Partial<Record<NavId, NavCount>>

const sum = (repos: RepoCardData[], f: (r: RepoCardData) => number): number =>
  repos.reduce((n, r) => n + f(r), 0)

export const navCounts = (repos: RepoCardData[]): NavCounts => {
  const out: NavCounts = {}
  const running = sum(repos, (r) => r.running)
  const failed = sum(repos, (r) => r.failed_24h)
  const prs = sum(repos, (r) => r.open_prs)
  const findings = sum(repos, (r) => r.last_run?.findings ?? 0)
  if (repos.length > 0) out.repos = { value: repos.length, tone: 'neutral', label: 'repositories' }
  if (running > 0) out.runs = { value: running, tone: 'accent', label: 'running now' }
  if (prs > 0) out.prs = { value: prs, tone: 'neutral', label: 'open pull requests' }
  if (failed > 0) out.failures = { value: failed, tone: 'danger', label: 'failed in 24 hours' }
  if (findings > 0) out.insights = { value: findings, tone: 'warn', label: 'findings in the latest runs' }
  return out
}

export const recentRuns = (repos: RepoCardData[], limit: number): RunSummary[] =>
  repos
    .flatMap((r) => (r.last_run ? [r.last_run] : []))
    .toSorted((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
    .slice(0, limit)
