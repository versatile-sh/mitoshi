import type { RunSummary } from '../../model/types'
import { isFailed, newestFirst } from '../fleet/derive'

/** The failed and timed-out runs, newest first. */
export const failedRuns = (runs: RunSummary[]): RunSummary[] => newestFirst(runs.filter(isFailed))

/** The ISO time a finished run ended: its start plus its duration. */
export const failedAt = (r: RunSummary): string => {
  const start = Date.parse(r.created_at)
  return Number.isFinite(start) ? new Date(start + r.duration_s * 1000).toISOString() : r.created_at
}
