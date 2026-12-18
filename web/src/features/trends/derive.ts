import { rangeSeconds, type TimeRange } from '../../app/range'
import { getPrefs } from '../../lib/prefs'
import type { RunSummary } from '../../model/types'
import { isFailed } from '../fleet/derive'
import { bucketSize, floorTo, HOUR } from './chartKit'

export { bucketSize }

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

export const TREND_MIN_PCT = 10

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
