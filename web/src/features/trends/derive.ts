import { rangeSeconds, type TimeRange } from '../../app/range'
import type { RunSummary } from '../../model/types'
import { isFailed } from '../fleet/derive'

export type Bucket = {
  start: number
  end: number
  runs: number
  finished: number
  failed: number
  p50: number | null
  p95: number | null
  queueP50: number | null
  costUsd: number | null
}

export type Summary = {
  runs: number
  running: number
  finished: number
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

const MIN = 60_000
const HOUR = 3_600_000
const DAY = 86_400_000

export const TREND_MIN_PCT = 10

/** The bucket width, in milliseconds, that keeps a chart of this span at roughly 12 to 30 points. */
export const bucketSize = (spanMs: number): number => {
  if (spanMs <= HOUR) return 5 * MIN
  if (spanMs <= 6 * HOUR) return 30 * MIN
  if (spanMs <= 24 * HOUR) return 2 * HOUR
  if (spanMs <= 7 * DAY) return 12 * HOUR
  return DAY
}

/** Nearest-rank percentile of an ascending list; null when it is empty. */
export const percentile = (sorted: number[], p: number): number | null => {
  if (sorted.length === 0) return null
  const rank = Math.max(1, Math.ceil((p / 100) * sorted.length))
  return sorted[Math.min(sorted.length, rank) - 1] ?? null
}

const ascending = (xs: number[]): number[] => xs.toSorted((a, b) => a - b)

const isFinished = (r: RunSummary): boolean =>
  r.status === 'completed' && r.conclusion !== 'cancelled' && r.conclusion !== 'skipped'

const sum = (xs: number[]): number | null => (xs.length === 0 ? null : xs.reduce((a, b) => a + b, 0))

const costs = (runs: RunSummary[]): number[] =>
  runs.flatMap((r) => (typeof r.cost_usd === 'number' ? [r.cost_usd] : []))

const queues = (runs: RunSummary[]): number[] =>
  runs.flatMap((r) => (r.status === 'completed' && (r.queue_s ?? 0) > 0 ? [r.queue_s ?? 0] : []))

export const summarize = (runs: RunSummary[]): Summary => {
  const done = runs.filter(isFinished)
  const failed = done.filter(isFailed).length
  const durations = ascending(done.map((r) => r.duration_s))
  return {
    runs: runs.length,
    running: runs.filter((r) => r.status !== 'completed').length,
    finished: done.length,
    failed,
    failureRate: done.length === 0 ? null : (100 * failed) / done.length,
    p50: percentile(durations, 50),
    p95: percentile(durations, 95),
    queueP50: percentile(ascending(queues(runs)), 50),
    costUsd: sum(costs(runs)),
  }
}

const extent = (runs: RunSummary[]): { first: number; last: number } | null => {
  const times = runs.map((r) => Date.parse(r.created_at)).filter(Number.isFinite)
  return times.length === 0 ? null : { first: Math.min(...times), last: Math.max(...times) }
}

/** Buckets of `size` ms from the first run (or `from`, if later) to `to`; empty buckets stay so gaps show. */
export const bucketRuns = (
  runs: RunSummary[],
  size: number,
  from: number | null,
  to: number | null,
): Bucket[] => {
  const ext = extent(runs)
  if (ext === null) return []
  const first = Math.floor(Math.max(from ?? ext.first, ext.first) / size) * size
  const last = Math.max(to ?? ext.last, ext.last)
  const buckets: Bucket[] = []
  for (let start = first; start <= last; start += size) {
    const inside = runs.filter((r) => {
      const t = Date.parse(r.created_at)
      return t >= start && t < start + size
    })
    const s = summarize(inside)
    buckets.push({
      start,
      end: start + size,
      runs: s.runs,
      finished: s.finished,
      failed: s.failed,
      p50: s.p50,
      p95: s.p95,
      queueP50: s.queueP50,
      costUsd: s.costUsd,
    })
  }
  return buckets
}

const trendOf = (finished: RunSummary[]): number | null => {
  if (finished.length < 4) return null
  const ordered = finished.toSorted((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at))
  const half = Math.floor(ordered.length / 2)
  const older = percentile(ascending(ordered.slice(0, half).map((r) => r.duration_s)), 50)
  const newer = percentile(ascending(ordered.slice(-half).map((r) => r.duration_s)), 50)
  if (older === null || newer === null || older <= 0) return null
  return (100 * (newer - older)) / older
}

/** Per-workflow duration percentiles and the move of the median between the older and the newer half of its runs, slowest first. */
export const workflowStats = (runs: RunSummary[]): WorkflowStat[] => {
  const groups = new Map<string, RunSummary[]>()
  for (const r of runs) groups.set(r.workflow, [...(groups.get(r.workflow) ?? []), r])
  const stats = [...groups].map(([workflow, group]): WorkflowStat => {
    const done = group.filter(isFinished)
    const durations = ascending(done.map((r) => r.duration_s))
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

export type Direction = 'up' | 'down' | 'flat'

export const directionOf = (pct: number | null): Direction =>
  pct === null || Math.abs(pct) < TREND_MIN_PCT ? 'flat' : pct > 0 ? 'up' : 'down'

/** The window the selected range covers at `now`, in epoch milliseconds. */
export const windowOf = (time: TimeRange, now: number): { from: number; to: number } =>
  time.kind === 'custom'
    ? { from: Date.parse(time.from), to: Date.parse(time.to) }
    : { from: now - rangeSeconds[time.preset] * 1000, to: now }

/** Buckets of the runs over the selected range; with no window (demo data) they follow the runs themselves. */
export const bucketsFor = (
  runs: RunSummary[],
  time: TimeRange,
  live: boolean,
  now: number,
): { buckets: Bucket[]; sizeMs: number } => {
  const win = live ? windowOf(time, now) : null
  const ext = extent(runs)
  const span = win ? win.to - win.from : ext ? ext.last - ext.first : 0
  const sizeMs = bucketSize(span)
  return { sizeMs, buckets: bucketRuns(runs, sizeMs, win?.from ?? null, win?.to ?? null) }
}
