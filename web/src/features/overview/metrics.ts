import { matchesRepo, matchesRun, type Variables } from '../../app/variables'
import type { HistogramBin } from '../../lib/chart'
import { percentile } from '../../lib/stats'
import { hasResult } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import { compareVerdict, previousSpan, type Span } from '../trends/compare'
import { summarize, type Summary } from '../trends/derive'

/** Compares only when every selected repository has history spanning both windows. */
export const fleetBaseline = (
  all: RunSummary[],
  repos: string[],
  vars: Variables,
  window: Span,
  current: Summary,
): Summary | null => {
  const span = previousSpan(window)
  const oldest = new Map<string, number>()
  const prior = all.filter((run) => {
    const time = Date.parse(run.created_at)
    if (!Number.isFinite(time)) return false
    oldest.set(run.repo, Math.min(oldest.get(run.repo) ?? Infinity, time))
    return time >= span.from && time < span.to && matchesRun(run, vars)
  })
  const selected = repos.filter((repo) => matchesRepo(repo, vars))
  if (!selected.length) return null
  const oldestHeld = Math.max(...selected.map((repo) => oldest.get(repo) ?? Infinity))
  if (!Number.isFinite(oldestHeld)) return null
  const previous = summarize(prior)
  return compareVerdict({ current, previous, previousSpan: span, oldestHeld }).ok ? previous : null
}

const WIDTHS = [
  1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14_400, 28_800, 43_200, 86_400, 172_800,
]

const MOST_BINS = 24
const LEAST_BINS = 5

const binsFor = (runs: number): number => Math.min(MOST_BINS, Math.max(10, Math.ceil(1.3 * Math.sqrt(runs))))

const spansFrom = (low: number, reach: number, most: number) => {
  const spans = (w: number): number => Math.floor(reach / w) - Math.floor(low / w) + 1
  const width = WIDTHS.find((w) => spans(w) <= most) ?? Math.ceil(reach / most)
  return { from: Math.floor(low / width) * width, width, count: spans(width) }
}

/** Finished runs counted in half-open spans of one round width, more of them the more runs there are. The spans start at zero unless the fastest run is far from it, and one open span at the end holds the slowest runs, so one stuck run does not flatten the rest. */
export const durationBins = (runs: readonly RunSummary[]): HistogramBin[] => {
  const took = runs
    .filter((r) => hasResult(r) && Number.isFinite(r.duration_s) && r.duration_s >= 0)
    .map((r) => r.duration_s)
    .toSorted((a, b) => a - b)
  const least = took[0]
  const most = took[took.length - 1]
  if (least === undefined || most === undefined) return []
  const usual = percentile(took, 98) ?? most
  const reach = most <= usual * 1.5 ? most : usual
  const fit = binsFor(took.length)
  const near = spansFrom(least, reach, fit)
  const { from, width, count } =
    least > reach / 3 && near.count >= LEAST_BINS ? near : spansFrom(0, reach, fit)
  const bins = Array.from({ length: count }, (_, i): HistogramBin => {
    const start = from + i * width
    return { from: start, to: start + width, count: 0, color: 'var(--viz-1)' }
  })
  const end = from + bins.length * width
  if (most >= end) bins.push({ from: end, to: Infinity, count: 0, color: 'var(--viz-1)' })
  for (const s of took) bins[Math.min(bins.length - 1, Math.floor((s - from) / width))]!.count += 1
  return bins
}
