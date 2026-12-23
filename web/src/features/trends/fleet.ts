import type { Series } from '../../lib/chart'
import { count, plural, signedDuration, signedPct } from '../../lib/format'
import { ratesOf } from '../../lib/rates'
import { asRecord, list, num, numOrNull, str, type Json } from '../../model/read'
import { readReads, type Reads } from '../performance/reads'

/** Runs, results and durations of one stretch of time; a duration is null when no run of it succeeded. */
export type Figures = {
  runs: number
  success: number
  failure: number
  cancelled: number
  other: number
  p50: number | null
  p95: number | null
  successPct: number | null
}

export type Bucket = Figures & { at: string }

/** The figures of everything, of one repository or of one workflow, beside those of the period before; a change is null when either side has too few runs. */
export type Group = {
  repo: string
  workflow: string
  now: Figures
  before: Figures | null
  deltaS: number | null
  deltaPct: number | null
  successPt: number | null
}

/** The run since which a workflow is slower or faster, and by how much. */
export type Change = {
  repo: string
  workflow: string
  event: string
  ref: string
  at: string
  run: { repo: string; id: number; attempt: number }
  number: number
  sha: string
  before: number
  after: number
  deltaPct: number
  runsBefore: number
  runsAfter: number
  standing: boolean
}

export type FleetTrends = {
  since: string
  until: string
  bucketS: number
  buckets: Bucket[]
  totals: Group
  repositories: Group[]
  workflows: Group[]
  changes: Change[]
  partialBefore: string | null
  reads: Reads
}

const figures = (v: unknown): Figures => {
  const r = asRecord(v)
  return {
    runs: num(r.runs),
    success: num(r.success),
    failure: num(r.failure),
    cancelled: num(r.cancelled),
    other: num(r.other),
    p50: numOrNull(r.p50_s),
    p95: numOrNull(r.p95_s),
    successPct: numOrNull(r.success_pct),
  }
}

const group = (r: Json): Group => ({
  repo: str(r.repo),
  workflow: str(r.workflow),
  now: figures(r.now),
  before: r.before ? figures(r.before) : null,
  deltaS: numOrNull(r.delta_s),
  deltaPct: numOrNull(r.delta_pct),
  successPt: numOrNull(r.success_delta_pt),
})

const change = (r: Json): Change => {
  const first = asRecord(r.first)
  return {
    repo: str(r.repo),
    workflow: str(r.workflow),
    event: str(r.event),
    ref: str(r.ref),
    at: str(r.at),
    run: { repo: str(first.repo) || str(r.repo), id: num(first.id), attempt: num(first.attempt) },
    number: num(r.number),
    sha: str(r.sha),
    before: num(r.before_s),
    after: num(r.after_s),
    deltaPct: num(r.delta_pct),
    runsBefore: num(r.runs_before),
    runsAfter: num(r.runs_after),
    standing: r.standing === true,
  }
}

export const readFleetTrends = (body: unknown): FleetTrends => {
  const r = asRecord(body)
  return {
    since: str(r.since),
    until: str(r.until),
    bucketS: num(r.bucket_s),
    buckets: list(r.buckets).map((b) => Object.assign(figures(b), { at: str(b.at) })),
    totals: group(asRecord(r.totals)),
    repositories: list(r.repositories).map(group),
    workflows: list(r.workflows).map(group),
    changes: list(r.changes).map(change),
    partialBefore: str(r.partial_before) || null,
    reads: readReads(r.reads),
  }
}

/** The runs of each interval by how they ended, for a stack with the failures on the baseline; cancelled and skipped runs only when there were any. */
export const resultsOver = (buckets: readonly Bucket[]): Series[] => {
  const of = (key: string, label: string, color: string, runsOf: (b: Bucket) => number): Series => {
    const values = buckets.map(runsOf)
    return { key, label, color, values, total: count(values.reduce((sum, v) => sum + v, 0)) }
  }
  const rest = of('other', 'Cancelled or skipped', 'var(--muted)', (b) => b.cancelled + b.other)
  return [
    of('failed', 'Failed', 'var(--failure)', (b) => b.failure),
    ...(rest.values.some((v) => v !== null && v > 0) ? [rest] : []),
    of('passed', 'Passed', 'var(--chart-passed)', (b) => b.success),
  ]
}

/** What the runs of an interval say about its durations: how many there were, or why there is no time. */
export const timedNote = (b: Bucket | undefined): string | null => {
  if (!b) return null
  if (b.runs === 0) return 'No run finished in this interval'
  return b.success === 0
    ? 'No run succeeded in this interval'
    : plural(b.success, 'run that succeeded', 'runs that succeeded')
}

/** The results of an interval in words, beside a rate that looks back further than it. */
export const resultNote = (b: Bucket | undefined): string | null => {
  if (!b) return null
  const decided = b.success + b.failure
  return decided === 0
    ? 'No run succeeded or failed in this interval'
    : `${count(b.success)} of ${count(decided)} succeeded in this interval`
}

/** How many results one point of the success rate looks back on. */
export const RATE_RUNS = 20

/** The success rate at each interval over the newest results up to it, `RATE_RUNS` or a few more, so that two runs of a quiet night are not drawn as a collapse; null where no run finished and before half of them were seen. */
export const rollingRate = (buckets: readonly Bucket[]): (number | null)[] => {
  const all = buckets.reduce((n, b) => n + b.success + b.failure, 0)
  const least = Math.min(RATE_RUNS / 2, all)
  return buckets.map((b, i) => {
    if (b.success + b.failure === 0) return null
    let good = 0
    let seen = 0
    for (let j = i; j >= 0 && seen < RATE_RUNS; j--) {
      good += buckets[j]!.success
      seen += buckets[j]!.success + buckets[j]!.failure
    }
    return seen >= least ? ratesOf(good, seen - good).passedPct : null
  })
}

const SIDE = 5

/** Whether a workflow has the runs that a step needs, five on each side of it; those of the period before count too. */
export const isComparable = (g: Group): boolean => g.now.success + (g.before?.success ?? 0) >= 2 * SIDE

/** The word for a step: a duration that went up is slower. */
export const wayOf = (c: Change): 'slower' | 'faster' => (c.deltaPct > 0 ? 'slower' : 'faster')

const events: Record<string, string> = {
  pull_request: 'pull requests',
  push: 'pushes',
  schedule: 'scheduled runs',
  workflow_dispatch: 'manual runs',
  merge_group: 'the merge queue',
}

/** The runs a step was found in, as a person says it: the event, and the default branch when that is what they ran on. */
export const runsOf = (c: Change): string => {
  const event = events[c.event] ?? (c.event ? `${c.event.replaceAll('_', ' ')} runs` : 'runs')
  return c.ref === 'default' && c.event === 'push' ? `${event} to the default branch` : event
}

/** The label of a change on the time axis: the workflow only when several are drawn together. */
export const markText = (c: Change, named: boolean): string =>
  `${named ? `${c.repo.split('/').pop() ?? c.repo} ${c.workflow} ` : ''}${signedPct(c.deltaPct)}`

/** How a figure moved against the period before, for the line under it. */
export const moved = (
  g: Group,
): { text: string; tone: 'ok' | 'warn' | 'neutral'; dir?: 'up' | 'down' } | null => {
  if (g.deltaPct === null || g.deltaS === null) return null
  if (Math.abs(g.deltaPct) < 2) return { text: 'steady', tone: 'neutral' }
  return {
    text: `${signedPct(g.deltaPct)} (${signedDuration(g.deltaS)})`,
    tone: g.deltaPct > 0 ? 'warn' : 'ok',
    dir: g.deltaPct > 0 ? 'up' : 'down',
  }
}

/** The groups by the size of their change, with those that cannot be compared last. */
export const bySwing = (groups: readonly Group[]): Group[] =>
  groups.toSorted(
    (a, b) =>
      Math.abs(b.deltaS ?? 0) * b.now.runs - Math.abs(a.deltaS ?? 0) * a.now.runs ||
      b.now.runs - a.now.runs ||
      a.repo.localeCompare(b.repo),
  )
