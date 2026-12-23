import { useConfig } from '../../app/config'
import { useNow } from '../../lib/now'
import type { Status } from '../../model/types'

/** The time of a run or a job as the server said it, with when it began: `started_at`, or `created_at` for the first attempt of a run. */
export type Timed = {
  status: Status
  duration_s: number
  created_at?: string
  started_at?: string | null
}

/** The time of the page, each second, while something `moves`; null when nothing does and for the sample data, which stands still. */
export const useSeconds = (moves: boolean): number | null => {
  const live = useConfig().mode !== 'demo' && moves
  const now = useNow(live ? 1000 : null)
  return live ? now : null
}

/** How long a run or a job has taken at `now`: its own time once it ended, the time since it began before that. */
export const elapsedAt = (timed: Timed, now: number | null): number => {
  const from = timed.started_at || timed.created_at
  if (now === null || timed.status === 'completed' || !from) return timed.duration_s
  return Math.max(timed.duration_s, (now - Date.parse(from)) / 1000)
}

/** How long a run or a job has taken. Only the reader of one that still goes on renders again each second. */
export const useElapsed = (timed: Timed): number => elapsedAt(timed, useSeconds(timed.status !== 'completed'))
