import { useMemo } from 'react'
import { TimeSeries, type SeriesMark } from '../../lib/chart'
import { duration } from '../../lib/format'
import { Cell, Segmented, Skeleton } from '../../ui'
import type { PanelSize } from '../performance/ViewBody'
import {
  markText,
  RATE_RUNS,
  resultNote,
  resultsOver,
  rollingRate,
  timedNote,
  type FleetTrends,
} from './fleet'

export const trendCharts = ['duration', 'results', 'rate'] as const
/** What the chart of Trends draws over the range. */
export type TrendChart = (typeof trendCharts)[number]

const charts: Record<TrendChart, { label: string; info: string }> = {
  duration: {
    label: 'Duration',
    info: 'The usual time of the successful runs of each interval: half of them took this long or less. The band reaches up to the slowest 5%. A mark on the axis is the first run since which a workflow is slower or faster.',
  },
  results: { label: 'Results', info: 'How many runs finished in each interval, and how.' },
  rate: {
    label: 'Success rate',
    info: `Runs that succeeded out of the last ${RATE_RUNS} that succeeded or failed, at each interval. One failure in a quiet hour moves it by a step, not to zero.`,
  },
}

const options = trendCharts.map((value) => ({ value, label: charts[value].label }))

const axisOf = (data: FleetTrends) => {
  const step = data.bucketS * 1000
  const from = Date.parse(data.buckets[0]?.at ?? data.since)
  return { from, to: Math.max(Date.parse(data.until), from + step * data.buckets.length) }
}

type ChartProps = { data: FleetTrends; axis: { from: number; to: number } }

const Duration = ({ data, axis, named }: ChartProps & { named: boolean }) => {
  const { marks, series, band } = useMemo(() => {
    const p50 = data.buckets.map((x) => x.p50)
    const usual = data.totals.now.p50
    return {
      marks: data.changes.map((c): SeriesMark => ({ t: Date.parse(c.at), label: markText(c, named) })),
      series: [
        {
          key: 'p50',
          label: 'Usual',
          color: 'var(--viz-1)',
          values: p50,
          ...(usual === null ? {} : { total: duration(usual) }),
        },
      ],
      band: {
        label: 'Up to the slowest 5%',
        top: 'Slowest 5%',
        low: p50,
        high: data.buckets.map((x) => x.p95),
      },
    }
  }, [data, named])
  return (
    <TimeSeries
      label="Usual duration of the successful runs over time, with a band up to the slowest 5%"
      axis={axis}
      size={data.bucketS * 1000}
      form="line"
      kind="seconds"
      series={series}
      band={band}
      marks={marks}
      note={(i) => timedNote(data.buckets[i])}
    />
  )
}

const Results = ({ data, axis }: ChartProps) => {
  const series = useMemo(() => resultsOver(data.buckets), [data])
  return (
    <TimeSeries
      label="Runs finished over time by result"
      axis={axis}
      size={data.bucketS * 1000}
      form="stack"
      kind="count"
      series={series}
    />
  )
}

const Rate = ({ data, axis }: ChartProps) => {
  const series = useMemo(
    () => [
      { key: 'rate', label: 'Success rate', color: 'var(--success)', values: rollingRate(data.buckets) },
    ],
    [data],
  )
  return (
    <TimeSeries
      label="Success rate over time"
      axis={axis}
      size={data.bucketS * 1000}
      form="line"
      kind="percent"
      series={series}
      note={(i) => resultNote(data.buckets[i])}
    />
  )
}

/** `named` puts the workflow on the marks, `onChart` offers the other charts. */
export type OverTimeProps = {
  data: FleetTrends | undefined
  first: boolean
  stale: boolean
  named: boolean
  chart: TrendChart
  size: PanelSize
  onChart?: (chart: TrendChart) => void
}

/** The range over time: how long the runs took, how they ended, or how often they succeeded. */
export const OverTime = ({ data, first, stale, named, chart, size, onChart }: OverTimeProps) => {
  const axis = useMemo(() => (data ? axisOf(data) : null), [data])
  return (
    <Cell
      id="trends-time"
      title="Over time"
      size={size}
      info={charts[chart].info}
      data={data?.buckets}
      stale={stale}
      actions={
        onChart ? <Segmented label="Draw" value={chart} options={options} onChange={onChart} /> : undefined
      }
    >
      {first || !data || !axis ? (
        <Skeleton lines={5} />
      ) : chart === 'duration' ? (
        <Duration data={data} axis={axis} named={named} />
      ) : chart === 'results' ? (
        <Results data={data} axis={axis} />
      ) : (
        <Rate data={data} axis={axis} />
      )}
    </Cell>
  )
}
