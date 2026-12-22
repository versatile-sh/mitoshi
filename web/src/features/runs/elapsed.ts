import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'

type Timed = Pick<RunSummary, 'status' | 'duration_s' | 'created_at'>

/** How long a run has taken at an instant: its own time once it ended, the time since it was created before that. */
export const elapsedAt = (run: Timed, now: number): number =>
  run.status === 'completed'
    ? run.duration_s
    : Math.max(run.duration_s, (now - Date.parse(run.created_at)) / 1000)

/** How long a run has taken so far. Only the reader of a run that is still going renders again each second. */
export const useElapsed = (run: Timed): number =>
  elapsedAt(run, useNow(run.status === 'completed' ? null : 1000))
