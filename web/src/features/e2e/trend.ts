import { rangeSeconds, type TimeRange } from '../../app/range'
import type { Axis, Series } from '../../lib/chart'
import type { Outcome, TrendDay } from './types'

export const HOUR_MS = 3_600_000
export const DAY_MS = 24 * HOUR_MS

/** The time range as an axis that ends `now`, or where its own dates say. */
export const axisOf = (time: TimeRange, now: number): Axis =>
  time.kind === 'preset'
    ? { from: now - rangeSeconds[time.preset] * 1000, to: now }
    : { from: Date.parse(time.from), to: Date.parse(time.to) }

/** The trend on an axis without holes: one place per bucket, null where no run was. */
export type TrendFrame = { axis: Axis; size: number; points: (TrendDay | null)[] }

/** Puts the trend on the time range it was asked for, or on its own dates when all of it is older, as sample data is; null when there is none. */
export const frameOf = (days: readonly TrendDay[], size: number, range: Axis): TrendFrame | null => {
  const starts = new Map(days.map((d) => [Date.parse(d.at), d]))
  const at = [...starts.keys()].filter((t) => Number.isFinite(t))
  if (at.length === 0) return null
  const first = Math.min(...at)
  const end = Math.max(...at) + size
  const older = end <= range.from
  const from = Math.floor((older ? first : Math.min(first, range.from)) / size) * size
  const to = Math.ceil((older ? end : Math.max(end, range.to)) / size) * size
  return {
    axis: { from, to },
    size,
    points: Array.from(
      { length: Math.round((to - from) / size) },
      (_, i) => starts.get(from + i * size) ?? null,
    ),
  }
}

/** One figure of every bucket, null where no run was or none could tell. */
export const valuesOf = (frame: TrendFrame, of: (d: TrendDay) => number | null): (number | null)[] =>
  frame.points.map((d) => (d ? of(d) : null))

const percent = (v: number | null): number | null => (v === null ? null : v * 100)
const seconds = (v: number | null): number | null => (v === null ? null : v / 1000)

/** The runs of every bucket by result. */
export const runSeries = (frame: TrendFrame): Series[] => [
  {
    key: 'failed',
    label: 'With a failed test',
    color: 'var(--danger)',
    values: valuesOf(frame, (d) => d.failed_runs),
  },
  {
    key: 'clean',
    label: 'Clean',
    color: 'var(--chart-passed)',
    values: valuesOf(frame, (d) => d.runs - d.failed_runs),
  },
]

const results: readonly { outcome: Outcome; label: string; color: string }[] = [
  { outcome: 'failed', label: 'Failed', color: 'var(--danger)' },
  { outcome: 'flaky', label: 'Flaky', color: 'var(--warn-fill)' },
  { outcome: 'not_run', label: 'Not run', color: 'var(--result-not-run)' },
  { outcome: 'skipped', label: 'Skipped', color: 'var(--result-skipped)' },
  { outcome: 'passed', label: 'Passed', color: 'var(--chart-passed)' },
]

const always: ReadonlySet<Outcome> = new Set(['failed', 'passed'])

/** The tests of every bucket by result, without a result that no run of the range had. */
export const testSeries = (frame: TrendFrame): Series[] =>
  results
    .map(({ outcome, label, color }) => ({
      key: outcome,
      label,
      color,
      values: valuesOf(frame, (d) => d.totals[outcome]),
    }))
    .filter((s, i) => always.has(results[i]?.outcome ?? 'passed') || s.values.some((v) => (v ?? 0) > 0))

/** How long the runs of every bucket took: the usual time as the line, up to the slowest 5% as the band. */
export const timeSeries = (frame: TrendFrame) => {
  const middle = valuesOf(frame, (d) => seconds(d.p50_ms))
  return {
    series: [{ key: 'p50', label: 'Usual', color: 'var(--viz-1)', values: middle }] satisfies Series[],
    band: {
      label: 'Up to the slowest 5%',
      top: 'Slowest 5%',
      low: middle,
      high: valuesOf(frame, (d) => seconds(d.p95_ms)),
    },
  }
}

/** How many tests a run of every bucket had. */
export const sizeSeries = (frame: TrendFrame): Series[] => [
  { key: 'tests', label: 'Tests in a run', color: 'var(--viz-2)', values: valuesOf(frame, (d) => d.tests) },
]

/** The share of the runs of every bucket with a failed test, and with a flaky one. */
export const rateSeries = (frame: TrendFrame): Series[] => {
  const failing = valuesOf(frame, (d) => percent(d.pass_rate === null ? null : 1 - d.pass_rate))
  const flaky = valuesOf(frame, (d) => percent(d.flaky_rate))
  return [
    { key: 'failing', label: 'Failing', color: 'var(--danger)', values: failing },
    ...(flaky.some((v) => v !== null)
      ? [{ key: 'flaky', label: 'Flaky', color: 'var(--warn-fill)', values: flaky }]
      : []),
  ]
}
