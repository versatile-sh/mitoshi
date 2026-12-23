import { useMemo, useRef, useState, type ReactNode } from 'react'
import { setCompare, useCompare } from '../../app/compare'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { dateTime, duration, pct, plural, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import { panelParam } from '../../lib/panelLink'
import type { RunSummary } from '../../model/types'
import {
  Cell,
  Delta,
  ErrorState,
  Icon,
  Meter,
  Segmented,
  Skeleton,
  Switch,
  Table,
  Th,
  Tip,
  useFirstLoad,
} from '../../ui'
import { useFade } from '../../ui/fade'
import { ExportsBanner } from '../exports/ExportsBanner'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { useExtensionParts } from '../extensions/parts'
import { ClipText } from '../fleet/ClipText'
import { docsAction, GuidedEmpty, NothingInRange, routeAction } from '../onboarding/empty'
import { DurationDistribution } from '../overview/DurationDistribution'
import { RUN_LIMIT, useRepoRuns } from './api'
import { overlayValues } from './compare'
import {
  bucketsFor,
  summarize,
  TREND_MIN_PCT,
  workflowStats,
  type Bucket,
  type Frame,
  type Summary,
} from './derive'
import { Jobs, Runners } from './Jobs'
import { CostChart, DurationChart, FailureRateChart, RunsChart, WaitChart, type Previous } from './parts'
import { Queue } from './Queue'
import { Reliability } from './Reliability'
import { trendsViews, viewOfPanel } from './repoViews'
import { useComparison, type Comparison } from './useComparison'
import './trends.css'

type Metric = {
  id: string
  title: string
  meta?: string
  info: string
  chart: ReactNode
}

type Overlay = Record<'runs' | 'p50' | 'failure', Previous>

const failureOf = (b: Bucket): number | null => (b.finished === 0 ? null : (100 * b.failed) / b.finished)

const overlayOf = (frame: Frame, comparison: Comparison): Partial<Overlay> => {
  if (comparison.state !== 'ready') return {}
  const { buckets, shiftMs, summary } = comparison
  const over = (pick: (b: Bucket) => number | null, total: string): Previous => ({
    values: overlayValues(frame.buckets, buckets, shiftMs, pick),
    total,
  })
  return {
    runs: over((b) => b.runs, String(summary.runs)),
    p50: over((b) => b.p50, duration(summary.p50)),
    failure: over(failureOf, pct(summary.failureRate)),
  }
}

const Waiting = ({ summary, repo }: { summary: Summary; repo: string }) => (
  <GuidedEmpty
    title="No run has finished yet"
    why={`${plural(summary.runs, 'run is', 'runs are')} in this range and still running. This chart fills in as soon as one completes.`}
    action={routeAction({ name: 'repo', repo, tab: 'runs' }, 'Watch the running runs')}
  />
)

const noPrice = (
  <GuidedEmpty
    title="No priced runs"
    why={
      <>
        Cost needs a runner label with a known price. Set <code>cost.prices</code> in mitoshi.yaml for custom
        runners.
      </>
    }
    action={docsAction('CONFIG.md', 'Read the cost settings', '#cost')}
  />
)

const noWait = (
  <NothingInRange
    title="No wait was reported"
    why="The wait shows once the jobs of a finished run were read."
  />
)

type ChartsProps = {
  frame: Frame
  runs: readonly RunSummary[]
  summary: Summary
  repo: string
  comparison: Comparison
  stale: boolean
}

const metricsOf = ({ frame, runs, summary, repo }: ChartsProps, over: Partial<Overlay>): Metric[] => {
  const waiting = summary.finished === 0 ? <Waiting summary={summary} repo={repo} /> : null
  return [
    {
      id: 'trends-runs',
      title: 'Runs by result',
      info: 'Runs by the interval they started in, stacked by how they ended. Failures stand on the baseline, so their heights compare. Failed includes timed-out runs.',
      chart: <RunsChart frame={frame} runs={runs} previous={over.runs} />,
    },
    {
      id: 'trends-failures',
      title: 'Failure rate',
      ...(waiting ? {} : { meta: `${summary.failed} of ${summary.finished} failed` }),
      info: 'Failed and timed-out runs as a share of the finished runs of each interval. Cancelled and skipped runs are left out, and a gap is an interval without a finished run.',
      chart: waiting ?? <FailureRateChart frame={frame} summary={summary} previous={over.failure} />,
    },
    {
      id: 'trends-duration',
      title: 'Run duration',
      ...(waiting ? {} : { meta: `p95 ${duration(summary.p95)}` }),
      info: 'How long the finished runs of each interval took: the line is the median and the band reaches up to the 95th percentile, which one run in twenty exceeds.',
      chart: waiting ?? <DurationChart frame={frame} summary={summary} previous={over.p50} />,
    },
    {
      id: 'trends-wait',
      title: 'Queue wait',
      ...(summary.queueP50 === null ? {} : { meta: `median ${duration(summary.queueP50)}` }),
      info: 'Median time the runs of each interval waited for a runner. Runs without a reported wait are left out.',
      chart: waiting ?? (summary.queueP50 === null ? noWait : <WaitChart frame={frame} />),
    },
    {
      id: 'trends-cost',
      title: 'Estimated cost',
      ...(summary.costUsd === null ? {} : { meta: `${usd(summary.costUsd)} in range` }),
      info: 'Estimated billed runner cost of the runs that started in each interval, in USD at list prices. A gap is an interval without a priced run.',
      chart: summary.costUsd === null ? noPrice : <CostChart frame={frame} />,
    },
  ]
}

const Charts = (props: ChartsProps) => {
  const { frame, runs, comparison, stale } = props
  const over = useMemo(() => overlayOf(frame, comparison), [frame, comparison])
  const panels = metricsOf(props, over).map((m) => (
    <Cell
      key={m.id}
      id={m.id}
      size="fill"
      body="chart"
      title={m.title}
      info={m.info}
      meta={m.meta}
      stale={stale}
      data={frame.buckets.map((b) => ({
        from: new Date(b.start).toISOString(),
        runs: b.runs,
        finished: b.finished,
        failed: b.failed,
        p50_s: b.p50,
        p95_s: b.p95,
        queue_p50_s: b.queueP50,
        cost_usd: b.costUsd,
      }))}
    >
      <div className="hm-chart">{m.chart}</div>
    </Cell>
  ))
  return (
    <div className="panel-frame tr-charts">
      {panels.slice(0, 3)}
      <DurationDistribution id="trends-bands" size="fill" runs={runs} loading={false} stale={stale} />
      {panels.slice(3)}
    </div>
  )
}

const Workflows = ({ runs, stale }: { runs: RunSummary[]; stale: boolean }) => {
  const stats = useMemo(() => workflowStats(runs), [runs])
  const top = Math.max(1, ...stats.map((s) => s.p95 ?? 0))
  return (
    <Cell
      id="trends-workflows"
      size="fill"
      title="Workflows"
      info="Every workflow with a run in the range, the slowest first by the median duration of its finished runs."
      meta={`${stats.length}`}
      data={stats}
      stale={stale}
    >
      <Table label="Workflows, the slowest first" className="tr-lines" sticky>
        <thead>
          <tr>
            <Th>Workflow</Th>
            <Th num className="tr-w-count">
              Runs
            </Th>
            <Th num className="tr-w-count" tip="Failed and timed-out runs of all the finished ones.">
              Failed
            </Th>
            <Th
              className="tr-w-time is-wide"
              tip="The bar reaches the 95th percentile, on one scale for every row. The figures are the median and the 95th percentile."
            >
              Duration, median and p95
            </Th>
            <Th
              num
              className="tr-w-count tr-opt"
              tip="The median of the newer half of the runs against the older half. It needs four finished runs."
            >
              Change
            </Th>
          </tr>
        </thead>
        <tbody>
          {stats.map((s) => (
            <tr key={s.workflow}>
              <td>
                <ClipText className="trends-label">{s.workflow}</ClipText>
              </td>
              <td className="col-num mono">{s.runs}</td>
              <td className="col-num mono">{s.finished === 0 ? '–' : `${s.failed} of ${s.finished}`}</td>
              <td>
                <span className="trends-bar is-pair">
                  <Meter
                    label={`${s.workflow}, 95th percentile ${duration(s.p95)}`}
                    value={(100 * (s.p95 ?? 0)) / top}
                    tone="neutral"
                  />
                  <span className="mono">
                    {duration(s.p50)} · {duration(s.p95)}
                  </span>
                </span>
              </td>
              <td className="col-num tr-opt">
                <Delta pct={s.trendPct} floor={TREND_MIN_PCT} steady />
              </td>
            </tr>
          ))}
        </tbody>
      </Table>
    </Cell>
  )
}

const Compared = ({ comparison }: { comparison: Comparison }) => {
  switch (comparison.state) {
    case 'loading':
      return 'Reading the previous period'
    case 'blocked':
      return (
        <>
          Not compared
          <Tip tip={comparison.reason} placement="below" align="start">
            <Icon name="info" size={14} label="Why the periods are not compared" />
          </Tip>
        </>
      )
    case 'ready':
      return (
        <ClipText>{`Dotted: ${dateTime(comparison.span.from)} to ${dateTime(comparison.span.to)}`}</ClipText>
      )
    default:
      return null
  }
}

const Compare = ({ comparison }: { comparison: Comparison }) => {
  const compare = useCompare()
  return (
    <div className="tr-compare">
      <Switch label="Compare with the previous period" checked={compare} onChange={setCompare} />
      <span className="tr-compare-state" role="status">
        <Compared comparison={comparison} />
      </span>
    </div>
  )
}

const countOf = (summary: Summary, cutOff: boolean): string =>
  [
    plural(summary.runs, 'run'),
    `${summary.finished} finished`,
    ...(cutOff ? [`the newest ${RUN_LIMIT} of the range`] : []),
  ].join(' · ')

/** How a repository moves over the selected range: its charts on one screen, its workflows, and the views that explain them. */
export const TrendsTab = ({ repo }: { repo: string }) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(60_000)
  const [wanted, setWanted] = useState(() => viewOfPanel(panelParam()))
  const extended = useExtensionParts().panels.some((p) => p.on.includes('repository'))
  const view = wanted === 'extensions' && !extended ? 'charts' : wanted
  const { data, runs, held, isLoading, isError, error, refetch } = useRepoRuns(repo)
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const cutOff = held >= RUN_LIMIT
  const frame = useMemo(
    () => bucketsFor(runs, time, mode !== 'demo', now, cutOff),
    [runs, time, mode, cutOff, now],
  )
  const comparison = useComparison(repo, runs, frame.sizeMs)
  const stale = isError && data !== undefined
  const body = (): ReactNode => {
    if (view === 'extensions') return <ExtensionPanels on="repository" repo={repo} />
    if (view === 'jobs') return <Jobs repo={repo} />
    if (view === 'runners') return <Runners repo={repo} />
    if (view === 'queue') return <Queue repo={repo} runs={runs} />
    if (isError && data === undefined)
      return (
        <Cell id="trends-error" size="fill" title="Trends">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      )
    if (first)
      return (
        <Cell id="trends-loading" size="fill" title="Trends" data={[]}>
          <Skeleton lines={8} />
        </Cell>
      )
    if (runs.length === 0)
      return (
        <Cell id="trends-empty" size="fill" title="Trends" data={[]}>
          <NothingInRange
            title="No runs in this range"
            why="This repository has no run inside the selected time range and filters."
          />
        </Cell>
      )
    if (view === 'workflows') return <Workflows runs={runs} stale={stale} />
    if (view === 'health') return <Reliability runs={runs} />
    return (
      <Charts frame={frame} runs={runs} summary={summary} repo={repo} comparison={comparison} stale={stale} />
    )
  }
  const scrolls = view === 'queue' || view === 'extensions'
  const root = useRef<HTMLDivElement>(null)
  useFade(view, () => root.current?.lastElementChild)
  return (
    <div ref={root} className="fill-host tr-root">
      <div className="tr-bar">
        <p className="tr-count">{first ? 'Reading the runs' : countOf(summary, cutOff)}</p>
        {mode === 'demo' ? null : <Compare comparison={comparison} />}
        <Segmented label="Trends view" value={view} options={trendsViews(extended)} onChange={setWanted} />
      </div>
      <ExportsBanner runs={runs} repo={repo} />
      {scrolls ? (
        <div key={view} className="tr-view">
          {body()}
        </div>
      ) : (
        body()
      )}
    </div>
  )
}
