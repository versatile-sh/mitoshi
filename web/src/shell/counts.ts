import type { RepoCardData } from '../features/overview/types'
import type { Tone } from '../ui'
import type { NavId } from './nav'

export type NavCount = { value: number; tone: Tone; label: string }

export type NavCounts = Partial<Record<NavId, NavCount>>

const sum = (repos: RepoCardData[], f: (r: RepoCardData) => number): number =>
  repos.reduce((n, r) => n + f(r), 0)

/** The counts of the menu: only what asks for attention now, runs in progress and failures. */
export const navCounts = (repos: RepoCardData[]): NavCounts => {
  const out: NavCounts = {}
  const running = sum(repos, (r) => r.running)
  const failed = sum(repos, (r) => r.failed_24h)
  if (running > 0) out.runs = { value: running, tone: 'accent', label: 'running now' }
  if (failed > 0) out.failures = { value: failed, tone: 'danger', label: 'failed in 24 hours' }
  return out
}
