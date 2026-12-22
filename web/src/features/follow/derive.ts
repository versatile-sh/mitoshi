import { duration } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { runWorkflowLine } from '../../lib/runName'
import type { RunView } from '../../model/types'
import { statusLook } from '../../ui/Badge'
import type { Follow, Follows } from './types'

type RunId = { repo: string; id: number }

export const followKey = ({ repo, id }: RunId): string => `${repo}#${id}`

const same = (a: RunId, b: RunId): boolean => a.id === b.id && a.repo === b.repo

export const isOver = (f: Follow): boolean => f.status === 'completed'

export const findFollow = (all: Follows | undefined, run: RunId): Follow | undefined =>
  all?.follows.find((f) => same(f, run))

/** Whether any followed run can still change. */
export const isGoing = (all: Follows | undefined): boolean => all?.follows.some((f) => !isOver(f)) ?? false

/** The open run as a follow, so the menu shows it before the server has answered. */
export const followOf = ({ run, jobs }: RunView): Follow => {
  const all = jobs ?? []
  return {
    repo: run.repo,
    id: run.id,
    attempt: run.attempt,
    number: run.number ?? 0,
    workflow: run.workflow,
    title: run.title ?? '',
    branch: run.branch ?? '',
    status: run.status,
    conclusion: run.conclusion ?? '',
    startedAt: run.started_at ?? run.created_at,
    endedAt: run.completed_at ?? '',
    jobsDone: all.filter((j) => j.status === 'completed').length,
    jobsTotal: all.length,
    jobsFailed: all.filter((j) => j.conclusion === 'failure' || j.conclusion === 'timed_out').length,
    expectedS: 0,
    sinks: [],
    note: '',
  }
}

export const withFollow = (all: Follows, f: Follow): Follows => ({
  ...all,
  follows: findFollow(all, f) ? all.follows.map((o) => (same(o, f) ? f : o)) : [f, ...all.follows],
})

export const withoutFollow = (all: Follows, run: RunId): Follows => ({
  ...all,
  follows: all.follows.filter((f) => !same(f, run)),
})

/** The followed runs that ended between two answers; the first answer of a visit announces nothing. */
export const endedSince = (before: Follows | undefined, after: Follows): Follow[] =>
  after.follows.filter((f) => {
    const then = findFollow(before, f)
    return then !== undefined && isOver(f) && (!isOver(then) || then.attempt < f.attempt)
  })

/** The runs that go on first, then the ones that ended. */
export const followRows = (all: Follows | undefined): Follow[] =>
  (all?.follows ?? []).toSorted((a, b) => Number(isOver(a)) - Number(isOver(b)))

/** The part of the jobs that is done, from 0 to 1. */
export const donePart = (f: Follow): number => (f.jobsTotal > 0 ? f.jobsDone / f.jobsTotal : 0)

const lasted = (f: Follow): string => {
  const s = (Date.parse(f.endedAt) - Date.parse(f.startedAt)) / 1000
  return Number.isFinite(s) && s >= 0 ? duration(s) : ''
}

/** How a run ended, in one line: its result, how long it took and how many jobs broke it. */
export const endLine = (f: Follow): string => {
  const { label } = statusLook('completed', f.conclusion)
  const took = lasted(f)
  const after = took === '' ? '' : f.conclusion === 'success' ? ` in ${took}` : ` after ${took}`
  const broke = f.jobsFailed > 0 ? ` · ${f.jobsFailed} of ${f.jobsTotal} jobs failed` : ''
  return `${label}${after}${broke}`
}

/** Where a run belongs: its repository and, when its name does not say it, its workflow and number. */
export const placeLine = (f: Follow): string =>
  [nameOf(f.repo), runWorkflowLine({ ...f, number: f.number || undefined })].filter(Boolean).join(' · ')
