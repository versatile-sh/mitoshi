import { exact } from '../../lib/chart/forms/exact'
import { duration, plural } from '../../lib/format'
import type { QueueGroup, QueueKind, QueueReport, SaturationSeries, StatsCoverage } from '../../model/types'
import { needed, targetName, type Capacity } from './plan'

/** The wait of the slowest jobs from which a label is marked: past a minute people start to notice. */
export const LATE_S = 60

const kinds: Record<QueueKind, string> = {
  'github-hosted': 'GitHub-hosted',
  larger: 'Larger runner',
  'self-hosted': 'Self-hosted',
  arc: 'ARC scale set',
}

export const kindName = (kind: QueueKind): string => kinds[kind]

/** A number of jobs in words. */
export const jobsOf = (n: number): string => `${exact('count', n)} ${n === 1 ? 'job' : 'jobs'}`

/** How many runs the jobs were read from, or an empty string when it was all of them. */
export const readLine = ({ runs_analysed, runs_considered, pending = 0 }: StatsCoverage): string =>
  runs_analysed >= runs_considered
    ? ''
    : `Read from ${exact('count', runs_analysed)} of ${exact('count', runs_considered)} runs${pending > 0 ? `, ${exact('count', pending)} still loading` : ''}.`

/** One runner label: how its jobs waited, the replay with other numbers of runners, and its load over the range. */
export type LabelWait = {
  group: QueueGroup
  capacity: Capacity | undefined
  load: SaturationSeries | undefined
}

/** The runner labels of an answer, the longest wait first, each with what else is known of it. */
export const labelWaits = (
  report: QueueReport | undefined,
  capacity: readonly Capacity[],
): readonly LabelWait[] =>
  (report?.labels ?? [])
    .toSorted((a, b) => b.wait_p95_s - a.wait_p95_s || b.jobs - a.jobs)
    .map((group) => ({
      group,
      capacity: capacity.find((c) => c.label === group.label),
      load: report?.saturation.series.find((s) => s.label === group.label),
    }))

/** Whether a runner needs more machines: how many keep the target, against those that are there. */
export const answerOf = (c: Capacity, target: number): string => {
  const need = needed(c, target)
  if (need === null)
    return `More machines would not help: a free one takes ${duration(c.startS)} to start, longer than the ${targetName(target)} you accept.`
  const goal = `for 95 of 100 jobs to start within ${targetName(target)}`
  const some = plural(need, 'machine')
  const are = need === 1 ? 'is' : 'are'
  const short = c.now !== null && need > c.now
  const answer = c.atLeast
    ? `At least ${some} ${are} needed ${goal}`
    : `${some} ${are} ${short ? 'needed' : 'enough'} ${goal}`
  if (c.now === null) return `${answer}. Fewer than 5 of 100 jobs waited 30s or longer, so none is missing.`
  const online = c.source === 'online'
  if (short)
    return `${answer}, ${need - c.now} more than the ${c.now} ${online ? 'online' : 'that ran at once while a job waited'}.`
  const there = online
    ? `${c.now} ${c.now === 1 ? 'is' : 'are'} online`
    : `${c.now} ran at once while a job waited`
  return (c.measuredP95 ?? 0) > target
    ? `More machines would not have helped: ${some} ${are} enough ${goal}, and ${there}. The wait has another cause.`
    : `${answer}, and ${there}.`
}

const MATTERS = 0.05

/** Which jobs the waits leave out and why, or an empty string while they are fewer than would move the slowest 5%. */
export const skippedLine = ({ unstarted, invalid }: QueueReport['skipped'], counted: number): string => {
  const out = unstarted + invalid
  if (out === 0 || out < MATTERS * (out + counted)) return ''
  const start = `${jobsOf(out)} ${out === 1 ? 'is' : 'are'} left out: `
  if (invalid === 0) return `${start}${out === 1 ? 'it has' : 'they have'} not started.`
  const untimed = 'GitHub gave no right start time for '
  return unstarted === 0
    ? `${start}${untimed}${out === 1 ? 'it' : 'them'}.`
    : `${start}${exact('count', unstarted)} ${unstarted === 1 ? 'has' : 'have'} not started, and ${untimed}${exact('count', invalid)}.`
}

/** A wait in words: what is usual, and how long the slowest jobs waited at least. */
export const spreadOf = (usual: number, slowest: number): string =>
  `Usually ${duration(usual)}, the slowest 5% ${duration(slowest)} or more`

/** The self-hosted runners behind a label, or why they are not known; null for a label that GitHub runs. */
export const runnersOf = (load: SaturationSeries, report: QueueReport): string | null => {
  if (load.runners_online !== null) return `${load.runners_online} online, ${load.runners_busy ?? 0} busy`
  return load.kind === 'self-hosted' || load.kind === 'arc'
    ? `Not known: ${report.runners.reason ?? 'the list of runners could not be read'}`
    : null
}
