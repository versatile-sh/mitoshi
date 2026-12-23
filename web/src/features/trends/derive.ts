import { rangeSeconds, type TimeRange } from '../../app/range'
import { getPrefs } from '../../lib/prefs'
import { ratesOf, ratesOver } from '../../lib/rates'
import { percentile, sum } from '../../lib/stats'
import { timesOf } from '../../lib/usual'
import { hasResult } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import { isFailed } from '../fleet/derive'
import type { TimeBucket } from '../../lib/chart/buckets'
import { bucketSize, floorTo, HOUR } from '../../lib/chart/chartKit'

export { bucketSize }

/** The runs of one interval; `finished` counts those that passed or failed, and `timed` those of them that the durations are made of. */
export type Bucket = TimeBucket & {
  runs: number
  finished: number
  timed: number
  failed: number
  p50: number | null
  p95: number | null
  queueP50: number | null
  costUsd: number | null
}

/** What a set of runs comes to; `finished` counts those that passed or failed, which the failure rate is of, and `timed` those of them that the durations are made of. */
export type Summary = {
  runs: number
  running: number
  finished: number
  timed: number
  failed: number
  failureRate: number | null
  p50: number | null
  p95: number | null
  queueP50: number | null
  costUsd: number | null
}

export type WorkflowStat = {
  workflow: string
  runs: number
  finished: number
  failed: number
  p50: number | null
  p95: number | null
  trendPct: number | null
}

export const TREND_MIN_PCT = 10

export { percentile }

const ascending = (xs: number[]): number[] => xs.toSorted((a, b) => a - b)

const sumOrNull = (xs: number[]): number | null => (xs.length === 0 ? null : sum(xs))

const costs = (runs: RunSummary[]): number[] =>
  runs.flatMap((r) => (typeof r.cost_usd === 'number' ? [r.cost_usd] : []))

const queues = (runs: RunSummary[]): number[] =>
  runs.flatMap((r) => (r.status === 'completed' && (r.queue_s ?? 0) > 0 ? [r.queue_s ?? 0] : []))

export const summarize = (runs: RunSummary[]): Summary => {
  const rates = ratesOver(runs)
  const durations = timesOf(runs)
  return {
    runs: runs.length,
    running: runs.filter((r) => r.status !== 'completed').length,
    finished: rates.of,
    timed: durations.length,
    failed: rates.failed,
    failureRate: rates.failedPct,
    p50: percentile(durations, 50),
    p95: percentile(durations, 95),
    queueP50: percentile(ascending(queues(runs)), 50),
    costUsd: sumOrNull(costs(runs)),
  }
}

/** The failure rate of one interval, null when no run of it passed or failed. */
export const failureOf = ({ finished, failed }: Bucket): number | null =>
  ratesOf(finished - failed, failed).failedPct

const extent = (runs: RunSummary[]): { first: number; last: number } | null => {
  const times = runs.map((r) => Date.parse(r.created_at)).filter(Number.isFinite)
  return times.length === 0 ? null : { first: Math.min(...times), last: Math.max(...times) }
}

/** Buckets of `size` ms from `from` (or the first run) to `to` (or the last run), aligned to the wall clock of `zone`; empty buckets stay so gaps show. */
export const bucketRuns = (
  runs: RunSummary[],
  size: number,
  from: number | null,
  to: number | null,
  zone: string = getPrefs().timezone,
): Bucket[] => {
  const ext = extent(runs)
  if (ext === null) return []
  const first = floorTo(from ?? ext.first, size, zone)
  const last = Math.max(to ?? ext.last, ext.last)
  const starts: number[] = []
  for (let start = first; start <= last; start = floorTo(start + size * 1.5, size, zone)) starts.push(start)
  const groups: RunSummary[][] = starts.map(() => [])
  for (const r of runs) {
    const t = Date.parse(r.created_at)
    const i = starts.findLastIndex((s) => s <= t)
    if (i >= 0) groups[i]?.push(r)
  }
  return starts.map((start, i) => {
    const s = summarize(groups[i] ?? [])
    return {
      start,
      end: starts[i + 1] ?? start + size,
      runs: s.runs,
      finished: s.finished,
      timed: s.timed,
      failed: s.failed,
      p50: s.p50,
      p95: s.p95,
      queueP50: s.queueP50,
      costUsd: s.costUsd,
    }
  })
}

const trendOf = (finished: RunSummary[]): number | null => {
  if (finished.length < 4) return null
  const ordered = finished.toSorted((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at))
  const half = Math.floor(ordered.length / 2)
  const older = percentile(timesOf(ordered.slice(0, half)), 50)
  const newer = percentile(timesOf(ordered.slice(-half)), 50)
  if (older === null || newer === null || older <= 0) return null
  return (100 * (newer - older)) / older
}

/** Per-workflow duration percentiles and the move of the median between the older and the newer half of its runs, slowest first. */
export const workflowStats = (runs: RunSummary[]): WorkflowStat[] => {
  const groups = new Map<string, RunSummary[]>()
  for (const r of runs) groups.set(r.workflow, [...(groups.get(r.workflow) ?? []), r])
  const stats = [...groups].map(([workflow, group]): WorkflowStat => {
    const done = group.filter(hasResult)
    const durations = timesOf(done)
    return {
      workflow,
      runs: group.length,
      finished: done.length,
      failed: done.filter(isFailed).length,
      p50: percentile(durations, 50),
      p95: percentile(durations, 95),
      trendPct: trendOf(done),
    }
  })
  return stats.toSorted(
    (a, b) => (b.p50 ?? -1) - (a.p50 ?? -1) || b.runs - a.runs || a.workflow.localeCompare(b.workflow),
  )
}

/** The window the selected range covers at `now`, in epoch milliseconds. */
export const windowOf = (time: TimeRange, now: number): { from: number; to: number } =>
  time.kind === 'custom'
    ? { from: Date.parse(time.from), to: Date.parse(time.to) }
    : { from: now - rangeSeconds[time.preset] * 1000, to: now }

export type Frame = { buckets: Bucket[]; sizeMs: number; from: number; to: number }

/** Buckets of the runs over the whole selected window, so a few runs sit where they happened; with no window (demo data) or a cut-off run list they start at the oldest run. */
export const bucketsFor = (
  runs: RunSummary[],
  time: TimeRange,
  live: boolean,
  now: number,
  cutOff = false,
  zone: string = getPrefs().timezone,
): Frame => {
  const win = live ? windowOf(time, now) : null
  const ext = extent(runs)
  const from = (cutOff || !win ? ext?.first : win.from) ?? now
  const to = Math.max((win ? win.to : ext?.last) ?? now, from + HOUR)
  const sizeMs = bucketSize(to - from)
  const buckets = bucketRuns(runs, sizeMs, from, to, zone)
  const first = buckets[0]
  const last = buckets[buckets.length - 1]
  return { buckets, sizeMs, from: first?.start ?? from, to: last?.end ?? to }
}
