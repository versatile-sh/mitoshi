import { duration, plural } from '../../lib/format'
import type { JobView, RunView, StepView } from '../../model/types'
import type { Attempt } from './attempts'
import { isKept, keptJobs, lanes, lanesOf, type Lane } from './derive'

type Times = Pick<JobView, 'started_at' | 'completed_at'>

const spanOf = ({ started_at, completed_at }: Times): number =>
  started_at && completed_at ? Math.max(0, (Date.parse(completed_at) - Date.parse(started_at)) / 1000) : 0

const stepAsItRan = (s: StepView, whole: number): StepView => {
  const duration_s = spanOf(s)
  return { ...s, duration_s, pct_of_job: whole > 0 ? Math.min(100, (100 * duration_s) / whole) : 0 }
}

/** A job as the attempt that ran it showed it: one that was not run again gets the time that it and its steps took then. */
export const asItRan = (j: JobView): JobView => {
  if (!isKept(j)) return j
  const duration_s = spanOf(j)
  const step_views = (j.step_views ?? []).map((s) => stepAsItRan(s, duration_s))
  return { ...j, kept: false, duration_s, step_views }
}

/** The attempt that ran a job which attempt `shown` did not run again: of two attempts it is the first, of more the last one that had begun when the job ended; null while the attempts are not known. */
export const ranIn = (
  job: Pick<JobView, 'completed_at'>,
  shown: number,
  attempts: readonly Attempt[],
): number | null => {
  if (shown === 2) return 1
  const ended = Date.parse(job.completed_at ?? '')
  return attempts.find((a) => a.attempt < shown && Date.parse(a.started_at) <= ended)?.attempt ?? null
}

/** The attempt that ran a job which was not run again, in words. */
export const fromEarlier = (attempt: number | null): string =>
  attempt === null ? 'an earlier attempt' : `attempt\u00a0${attempt}`

/** How long a job took that attempt `shown` did not run again, and in which one: `13s in attempt 1`; empty for one that never ran. */
export const tookThen = (job: JobView, shown: number): string => {
  const { duration_s } = asItRan(job)
  return duration_s > 0 ? `${duration(duration_s)} in ${fromEarlier(ranIn(job, shown, []))}` : ''
}

/** What is said of the jobs that an attempt did not run again, wherever the others are told; empty when there are none. */
export const notAgain = (n: number): string => (n > 0 ? `${plural(n, 'job')} did not run again.` : '')

/** The jobs of one earlier attempt that were not run again. */
export type Earlier = { from: number | null; count: number; lanes: Lane[] }

const inKept = (lane: Lane): Lane => ({ ...lane, key: `kept:${lane.key}` })

/** The jobs that this attempt did not run again, by the attempt that ran them, the newest of these first. */
export const earlierJobs = (view: RunView, attempts: readonly Attempt[]): Earlier[] => {
  const by = new Map<number | null, JobView[]>()
  for (const j of keptJobs(view)) {
    const from = ranIn(j, view.run.attempt, attempts)
    by.set(from, [...(by.get(from) ?? []), asItRan(j)])
  }
  return [...by]
    .toSorted(([a], [b]) => (b ?? 0) - (a ?? 0))
    .map(([from, all]) => ({ from, count: all.length, lanes: lanesOf(all, []).map(inKept) }))
}

/** Every group of the list of jobs, those that were not run again included. */
export const listedLanes = (view: RunView, attempts: readonly Attempt[]): Lane[] => [
  ...lanes(view),
  ...earlierJobs(view, attempts).flatMap((e) => e.lanes),
]
