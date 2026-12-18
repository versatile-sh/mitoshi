import { isFailed } from '../fleet/derive'
import type { RunSummary } from '../../model/types'

export type DayStat = { day: string; finished: number; failed: number; rate: number | null }

const DAY = 86_400_000

const dayOf = (iso: string): string => iso.slice(0, 10)

/** Failed over finished runs for every UTC day from the oldest to the newest run, empty days included. */
export const failureByDay = (runs: RunSummary[]): DayStat[] => {
  const done = runs.filter((r) => r.status === 'completed' && r.conclusion !== 'cancelled')
  if (done.length === 0) return []
  const times = done.map((r) => Date.parse(dayOf(r.created_at)))
  const first = Math.min(...times)
  const last = Math.max(...times)
  const counts = new Map<string, { finished: number; failed: number }>()
  for (const r of done) {
    const key = dayOf(r.created_at)
    const c = counts.get(key) ?? { finished: 0, failed: 0 }
    counts.set(key, { finished: c.finished + 1, failed: c.failed + (isFailed(r) ? 1 : 0) })
  }
  const days: DayStat[] = []
  for (let t = first; t <= last; t += DAY) {
    const day = new Date(t).toISOString().slice(0, 10)
    const c = counts.get(day) ?? { finished: 0, failed: 0 }
    days.push({ day, ...c, rate: c.finished === 0 ? null : (100 * c.failed) / c.finished })
  }
  return days
}

export const trendRepos = (picked: string[], followed: string[], limit: number): string[] =>
  (picked.length > 0 ? picked : followed).slice(0, limit)
