import { hasResult } from '../model/conclusion'
import type { RunSummary } from '../model/types'
import { plural } from './format'

/** Whether the time of a run says how long its workflow usually takes: it passed or failed, and it was not started again.
 * A later attempt often runs only the jobs that failed before, and a list of runs does not say which ones it ran. */
export const tellsUsual = (r: RunSummary): boolean => hasResult(r) && r.attempt <= 1 && r.duration_s > 0

/** The times of the runs that tell the usual one, the shortest first: every usual duration is the middle one of these. */
export const timesOf = (runs: readonly RunSummary[]): number[] =>
  runs.flatMap((r) => (tellsUsual(r) ? [r.duration_s] : [])).toSorted((a, b) => a - b)

/** What a usual duration counts, for the words behind every figure that shows one. */
export const USUAL_COUNTS =
  'Half of the runs took this long or less. Those count that passed or failed at their first attempt: a run that is started again often repeats only some of its jobs.'

/** Why runs have no usual duration, from how many of them passed or failed. */
export const noUsual = (decided: number): string =>
  decided === 0 ? 'No run passed or failed' : 'Every run was started again'

/** What an interval says beside its usual duration: how many runs passed or failed in it, or why it has none. */
export const timesNote = (decided: number, usual: number | null): string =>
  usual === null
    ? decided === 0
      ? 'No run passed or failed in this interval'
      : 'Every run of this interval was started again'
    : `${plural(decided, 'run')} passed or failed`
