import { useMemo } from 'react'
import { TimeSeries, type Series } from '../../lib/chart'
import { FEW_RUNS } from '../../lib/chart/chartKit'
import { duration, pct, plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { resultSeries } from '../shares/results'
import type { Bucket, Frame, Summary } from './derive'

type Values = (number | null)[]

/** The same measure over the period before: its value per current interval and over all of it. */
export type Previous = { values: Values; total: string }

/** What a chart means and what a good reading looks like, as a two-row definition aligned to the plot's left edge. */
export const Note = ({ means, good }: { means: string; good: string }) => (
  <dl className="tr-note">
    <div>
      <dt>Means</dt>
      <dd>{means}</dd>
    </div>
    <div>
      <dt>Good</dt>
      <dd>{good}</dd>
    </div>
  </dl>
)

const earlier = (label: string, color: string, previous: Previous | undefined): Series[] =>
  previous ? [{ key: 'previous', label, color, ...previous, before: true }] : []

const noteOf =
  ({ buckets }: Frame, say: (b: Bucket) => string | null) =>
  (i: number): string | null => {
    const b = buckets[i]
    return b ? say(b) : null
  }

type ChartOf<P> = { frame: Frame; previous?: Previous | undefined } & P

/** Runs per interval stacked by how they ended, failures at the base; `previous` is the number of runs before. */
export const RunsChart = ({ frame, runs, previous }: ChartOf<{ runs: readonly RunSummary[] }>) => {
  const series = useMemo(
    () => [
      ...resultSeries(runs, frame.buckets),
      ...earlier('All runs, previous period', 'var(--fg-soft)', previous),
    ],
    [runs, frame, previous],
  )
  return (
    <TimeSeries
      label="Runs per interval by result"
      axis={frame}
      size={frame.sizeMs}
      series={series}
      form="stack"
      kind="count"
      note={noteOf(frame, (b) => (b.runs === 0 ? 'No run started in this interval' : plural(b.runs, 'run')))}
    />
  )
}

/** The median duration of finished runs per interval with a band up to the p95. */
export const DurationChart = ({ frame, summary, previous }: ChartOf<{ summary: Summary }>) => {
  const { series, band } = useMemo(() => {
    const p50 = frame.buckets.map((b) => b.p50)
    const color = 'var(--viz-1)'
    return {
      series: [
        { key: 'p50', label: 'Median', color, values: p50, total: duration(summary.p50) },
        ...earlier('Median, previous period', color, previous),
      ],
      band: { label: 'Median to p95', top: 'p95', low: p50, high: frame.buckets.map((b) => b.p95) },
    }
  }, [frame, summary, previous])
  return (
    <TimeSeries
      label="Run duration per interval, median and p95"
      axis={frame}
      size={frame.sizeMs}
      series={series}
      band={band}
      form="line"
      kind="seconds"
      note={noteOf(frame, (b) =>
        b.runs === 0
          ? 'No run in this interval'
          : b.finished === 0
            ? 'No run finished in this interval'
            : `${plural(b.finished, 'finished run')}${b.finished < FEW_RUNS ? ', so p95 is the slowest one' : ''}`,
      )}
    />
  )
}

/** The share of finished runs that failed in each interval, as bars from a zero baseline. */
export const FailureRateChart = ({ frame, summary, previous }: ChartOf<{ summary: Summary }>) => {
  const series = useMemo(
    () => [
      {
        key: 'rate',
        label: 'Failure rate',
        color: 'var(--failure)',
        values: frame.buckets.map((b) => (b.finished === 0 ? null : (100 * b.failed) / b.finished)),
        total: pct(summary.failureRate),
      },
      ...earlier('Failure rate, previous period', 'var(--failure)', previous),
    ],
    [frame, summary, previous],
  )
  return (
    <TimeSeries
      label="Failure rate per interval"
      axis={frame}
      size={frame.sizeMs}
      series={series}
      form="bars"
      kind="percent"
      floor={10}
      note={noteOf(frame, (b) =>
        b.runs === 0
          ? 'No run in this interval'
          : b.finished === 0
            ? 'No run finished in this interval'
            : `${b.failed} of ${plural(b.finished, 'finished run')} failed`,
      )}
    />
  )
}

/** The median time runs waited for a runner in each interval, in the color of waiting. */
export const WaitChart = ({ frame }: { frame: Frame }) => {
  const series = useMemo(
    () => [
      {
        key: 'wait',
        label: 'Median wait',
        color: 'var(--chart-queue)',
        values: frame.buckets.map((b) => b.queueP50),
      },
    ],
    [frame],
  )
  return (
    <TimeSeries
      label="Median queue wait per interval"
      axis={frame}
      size={frame.sizeMs}
      series={series}
      form="line"
      kind="seconds"
      note={noteOf(frame, (b) =>
        b.runs === 0
          ? 'No run in this interval'
          : b.queueP50 === null
            ? 'No wait was reported in this interval'
            : plural(b.runs, 'run'),
      )}
    />
  )
}

/** The estimated cost of the runs created in each interval. */
export const CostChart = ({ frame }: { frame: Frame }) => {
  const series = useMemo(
    () => [
      {
        key: 'cost',
        label: 'Cost',
        color: 'var(--chart-mem)',
        values: frame.buckets.map((b) => b.costUsd),
      },
    ],
    [frame],
  )
  return (
    <TimeSeries
      label="Estimated cost per interval"
      axis={frame}
      size={frame.sizeMs}
      series={series}
      form="bars"
      kind="usd"
      note={noteOf(frame, (b) =>
        b.runs === 0
          ? 'No run in this interval'
          : b.costUsd === null
            ? 'No priced run in this interval'
            : plural(b.runs, 'run'),
      )}
    />
  )
}
