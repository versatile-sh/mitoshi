import { duration, plural, usd } from '../../lib/format'
import { isFailedItem } from '../../model/conclusion'
import type { JobView, Run, RunView } from '../../model/types'
import { isKept } from '../run/derive'
import type { ActionPath } from './types'

/** A change of a run that is asked about before it is sent. */
export type RunAsk = 'rerun' | 'rerun-failed' | 'cancel'

/** The run a question is about, as a list or its page knows it. */
export type AskedRun = Pick<Run, 'repo' | 'id' | 'workflow' | 'number'>

/** What is asked, what happens then and to which jobs, what stays as it is, and what is said once GitHub took it. */
export type RunQuestion = {
  title: string
  confirm: string
  keep: string
  path: ActionPath
  happens: string
  failed: Pick<JobView, 'id' | 'name'>[]
  stays: string
  sent: string
}

type Ask = (run: string, view: RunView | undefined) => RunQuestion

const SOON = 'The new attempt appears here in a moment.'

const lastTook = (view: RunView | undefined): string => {
  const took = view ? view.analysis.totals.wall_s || view.elapsed_s : 0
  if (!view || took <= 0 || view.jobs?.some(isKept)) return ''
  const cost = view.analysis.totals.cost_usd ?? 0
  return ` The last one took ${duration(took).replaceAll(' ', '\u00a0')}${cost >= 0.01 ? ` and cost about ${usd(cost)}` : ''}.`
}

const rerun: Ask = (run, view) => {
  const n = view?.jobs?.length ?? 0
  const who =
    n > 1 ? `All ${n} jobs of ${run} start` : `${n === 1 ? 'The job' : 'Every job'} of ${run} starts`
  return {
    title: 'Run all jobs again?',
    confirm: 'Run again',
    keep: 'Cancel',
    path: 'github/runs/rerun',
    happens: `${who} again as a new attempt.`,
    failed: [],
    stays: `Earlier attempts keep their logs and results.${lastTook(view)}`,
    sent: `GitHub starts ${run} again. ${SOON}`,
  }
}

const rerunFailed: Ask = (run, view) => {
  const failed = (view?.jobs ?? []).filter(isFailedItem)
  const one = failed.length === 1
  return {
    title: one ? 'Run the failed job again?' : 'Run the failed jobs again?',
    confirm: 'Run again',
    keep: 'Cancel',
    path: 'github/runs/rerun-failed',
    happens: `${failed.length > 0 ? plural(failed.length, 'failed job') : 'The failed jobs'} of ${run} ${one ? 'starts' : 'start'} again as a new attempt, with the jobs that need ${one ? 'it' : 'them'}.`,
    failed,
    stays: 'Jobs that passed keep their results, and earlier attempts keep their logs.',
    sent: `GitHub starts the failed jobs of ${run} again. ${SOON}`,
  }
}

const stopped = (run: string, jobs: readonly JobView[]): string => {
  const running = jobs.filter((j) => j.status === 'in_progress').length
  if (running > 0)
    return `${plural(running, 'running job')} of ${run} ${running === 1 ? 'stops' : 'stop'} now, and no other job starts.`
  const waiting = jobs.filter((j) => j.status !== 'completed').length
  if (waiting === 0) return `No other job of ${run} starts, and the run ends now.`
  if (waiting === jobs.length) return `No job of ${run} has started yet, and none will.`
  return waiting === 1
    ? `The waiting job of ${run} never starts, and the run ends now.`
    : `The ${waiting} waiting jobs of ${run} never start, and the run ends now.`
}

const kept = (jobs: readonly JobView[]): string => {
  const ended = jobs.filter((j) => j.status === 'completed').length
  if (ended === 0) return ''
  return ended === 1
    ? ' The job that ended keeps its result.'
    : ` The ${ended} jobs that ended keep their results.`
}

const cancel: Ask = (run, view) => {
  const jobs = view?.jobs
  return {
    title: 'Cancel this run?',
    confirm: 'Cancel run',
    keep: 'Keep it running',
    path: 'github/runs/cancel',
    happens: jobs ? stopped(run, jobs) : `The running jobs of ${run} stop now, and no other job starts.`,
    failed: [],
    stays: `A cancelled job cannot go on later, only start again.${jobs ? kept(jobs) : ' Jobs that ended keep their results.'}`,
    sent: `GitHub cancels ${run}. A running job can take a few minutes to end.`,
  }
}

const ASKS: Record<RunAsk, Ask> = { rerun, 'rerun-failed': rerunFailed, cancel }

/** The words of a question about a run; with the `view` of its newest attempt they count and name the jobs it touches. */
export const runQuestion = (ask: RunAsk, run: AskedRun, view?: RunView): RunQuestion =>
  ASKS[ask](run.number ? `${run.workflow} #${run.number}` : `this run of ${run.workflow}`, view)
