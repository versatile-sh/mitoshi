import { useMemo, useState, type ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { timeLabel, useTimeRange } from '../../app/range'
import { dateTime, duration, pct, plural, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Cell, Delta, ErrorState, Meter, Segmented, Skeleton, Table, useFirstLoad } from '../../ui'
import { ExportsBanner } from '../exports/ExportsBanner'
import { ClipText } from '../fleet/ClipText'
import { useJobsPending } from '../fleet/useJobsPending'
import { RUN_LIMIT, useRepoRuns } from './api'
import { overlayValues } from './compare'
import { Jobs } from './Jobs'
import { Queue } from './Queue'
import {
  CostChart,
  DurationChart,
  FailureRateChart,
  Note,
  RunsChart,
  WaitChart,
  type Previous,
} from './parts'
import { Reliability } from './Reliability'
import { TrendTiles } from './TrendTiles'
import { useComparison, type Comparison } from './useComparison'
import {
  bucketsFor,
  summarize,
  TREND_MIN_PCT,
  workflowStats,
  type Bucket,
  type Frame,
  type Summary,
} from './derive'
import './trends.css'
import { GuidedEmpty, NothingInRange, docsAction, routeAction } from '../onboarding/empty'

type View = 'charts' | 'workflows' | 'health' | 'jobs' | 'queue'

const Waiting = ({ summary, repo }: { summary: Summary; repo: string }) => (
  <GuidedEmpty
    title="No run has finished yet"
    why={`${plural(summary.runs, 'run is', 'runs are')} in this range and still running. This chart fills in as soon as one completes.`}
    action={routeAction({ name: 'repo', repo, tab: 'runs' }, 'Watch the running runs')}
  />
)

type Metric = {
  id: string
  title: string
  meta: string
  info: string
  means: string
  wide?: boolean
  needsFinished: boolean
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

const metricsOf = (
  frame: Frame,
  runs: readonly RunSummary[],
  summary: Summary,
  over: Partial<Overlay>,
): Metric[] => [
  {
    id: 'trends-runs',
    title: 'Runs',
    meta: `${summary.runs} in range`,
    info: 'How many runs were created in each interval, by how they ended. Failures stand at the base, so their heights compare.',
    means: 'The activity behind the other charts: how many runs each interval holds, and how they ended.',
    wide: true,
    needsFinished: false,
    chart: <RunsChart frame={frame} runs={runs} previous={over.runs} />,
  },
  {
    id: 'trends-duration',
    title: 'Run duration',
    meta: `p50 ${duration(summary.p50)} · p95 ${duration(summary.p95)}`,
    info: 'How long finished runs took in each interval: the line is the median (p50) and the band reaches up to the slow tail (p95).',
    means:
      'The line is the typical run and runs on over intervals without one. The band ends at p95, the slow tail that one run in twenty reaches.',
    needsFinished: true,
    chart: <DurationChart frame={frame} summary={summary} previous={over.p50} />,
  },
  {
    id: 'trends-failures',
    title: 'Failure rate',
    meta: `${pct(summary.failureRate)} overall`,
    info: 'Failed and timed-out runs over finished runs in each interval. Cancelled runs are left out.',
    means:
      'The share of finished runs that failed in each interval. A gap is an interval without a finished run.',
    needsFinished: true,
    chart: <FailureRateChart frame={frame} summary={summary} previous={over.failure} />,
  },
  {
    id: 'trends-queue',
    title: 'Queue time',
    meta: `p50 ${duration(summary.queueP50)}`,
    info: 'Median reported wait per completed run in each interval. Zero and missing waits are excluded.',
    means:
      'Only runs with a positive reported wait are included. The line runs on over intervals without one.',
    needsFinished: true,
    chart: <WaitChart frame={frame} />,
  },
  {
    id: 'trends-cost',
    title: 'Estimated cost · USD',
    meta: `${usd(summary.costUsd)} in range`,
    info: 'Estimated billed runner cost of the runs created in each interval, from list prices.',
    means:
      'What the runs of each interval cost, from list prices. A gap is an interval without a priced run.',
    needsFinished: false,
    chart: <CostChart frame={frame} />,
  },
]

const Charts = ({
  frame,
  runs,
  summary,
  repo,
  comparison,
}: {
  frame: Frame
  runs: readonly RunSummary[]
  summary: Summary
  repo: string
  comparison: Comparison
}) => {
  const priced = frame.buckets.some((b) => b.costUsd !== null)
  const over = useMemo(() => overlayOf(frame, comparison), [frame, comparison])
  const metrics = metricsOf(frame, runs, summary, over)
  return (
    <div className="tr-grid">
      {metrics.map((m) => (
        <Cell
          key={m.id}
          id={m.id}
          size="m"
          title={m.title}
          info={m.info}
          meta={m.meta}
          span={m.wide ? 'full' : 'narrow'}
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
          <div className={`tr-metric${m.wide ? ' is-slim' : ''}`}>
            {m.id === 'trends-cost' && !priced ? (
              <GuidedEmpty
                title="No priced runs"
                why={
                  <>
                    Cost needs a runner label with a known price. Set <code>cost.prices</code> in mitoshi.yaml
                    for custom runners.
                  </>
                }
                action={docsAction('CONFIG.md', 'Read the cost settings', '#cost')}
              />
            ) : summary.finished === 0 && m.needsFinished ? (
              <Waiting summary={summary} repo={repo} />
            ) : (
              m.chart
            )}
            <p className="muted tr-coverage">{m.means}</p>
          </div>
        </Cell>
      ))}
    </div>
  )
}

const Workflows = ({ runs }: { runs: RunSummary[] }) => {
  const stats = useMemo(() => workflowStats(runs), [runs])
  const top = Math.max(1, ...stats.map((s) => s.p95 ?? 0))
  return (
    <Cell
      id="trends-workflows"
      title="Slowest workflows"
      info="Workflows ranked by the median duration of their finished runs in the range. The move compares the older half of their runs with the newer half."
      meta={plural(stats.length, 'workflow', 'workflows')}
      data={stats}
    >
      {stats.length === 0 ? (
        <NothingInRange
          title="No workflows in this range"
          why="Workflows appear here as soon as they run inside the selected time range."
        />
      ) : (
        <>
          <Table sticky>
            <thead>
              <tr>
                <th scope="col">Workflow</th>
                <th scope="col" className="col-num">
                  Runs
                </th>
                <th scope="col">Duration p50 and p95</th>
                <th scope="col" className="col-num">
                  Failed
                </th>
                <th scope="col" className="col-num">
                  Move
                </th>
              </tr>
            </thead>
            <tbody>
              {stats.map((s) => (
                <tr key={s.workflow}>
                  <td className="trends-name">
                    <ClipText className="trends-label">{s.workflow}</ClipText>
                  </td>
                  <td className="col-num mono">{s.runs}</td>
                  <td className="trends-bar-cell">
                    <span className="trends-bar">
                      <Meter label={`p95 ${duration(s.p95)}`} value={(100 * (s.p95 ?? 0)) / top} />
                      <span className="mono">
                        {duration(s.p50)} · {duration(s.p95)}
                      </span>
                    </span>
                  </td>
                  <td className="col-num mono">{s.finished === 0 ? '–' : `${s.failed} of ${s.finished}`}</td>
                  <td className="col-num">
                    <Delta pct={s.trendPct} floor={TREND_MIN_PCT} steady />
                  </td>
                </tr>
              ))}
            </tbody>
          </Table>
          <Note
            means="The bar is the p95. The numbers beside it are p50 and p95."
            good="A short bar and a move that is steady or pointing down."
          />
        </>
      )}
    </Cell>
  )
}

const CompareNote = ({ comparison }: { comparison: Comparison }) => {
  if (comparison.state === 'off') return null
  const text =
    comparison.state === 'loading'
      ? 'Loading the previous period.'
      : comparison.state === 'blocked'
        ? `Comparison is off. ${comparison.reason}`
        : `Dotted lines and arrows compare with the previous period: ${dateTime(comparison.span.from)} to ${dateTime(comparison.span.to)}, ${comparison.summary.finished} finished runs.`
  return (
    <p className="tr-compare muted" role="status">
      {text}
    </p>
  )
}

/** Repository performance and reliability across the selected range. */
export const TrendsTab = ({ repo }: { repo: string }) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(60_000)
  const [view, setView] = useState<View>('charts')
  const { data, runs, held, isLoading, isError, error, refetch } = useRepoRuns(repo)
  const jobsPending = useJobsPending(repo)
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const cutOff = held >= RUN_LIMIT
  const frame = useMemo(
    () => bucketsFor(runs, time, mode !== 'demo', now, cutOff),
    [runs, time, mode, cutOff, now],
  )
  const comparison = useComparison(repo, runs, frame.sizeMs)

  if (isError && data === undefined)
    return (
      <Cell id="trends-error" size="m" title="Trends" body="chart">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  if (first)
    return (
      <Cell id="trends-loading" size="m" title="Trends" body="chart" data={[]}>
        <Skeleton lines={6} />
      </Cell>
    )
  return (
    <div className="tr-root">
      <ExportsBanner runs={runs} repo={repo} />
      <TrendTiles
        frame={frame}
        jobsPending={jobsPending}
        runs={runs}
        summary={summary}
        previous={comparison.state === 'ready' ? comparison.summary : null}
      />
      <CompareNote comparison={comparison} />
      <div className="tr-bar">
        <p className="tr-count">
          <strong className="mono">{summary.runs}</strong> {summary.runs === 1 ? 'run' : 'runs'} in range
          <span className="muted">
            {' '}
            · {timeLabel(time).toLowerCase()} · {summary.finished} finished, {summary.failed} failed
            {summary.running > 0 ? `, ${summary.running} running` : ''}
            {cutOff ? ` · the newest ${RUN_LIMIT} runs of the range` : ''}
          </span>
        </p>
        <Segmented
          label="Trends view"
          value={view}
          options={[
            { value: 'charts', label: 'Charts' },
            { value: 'workflows', label: 'Workflows' },
            { value: 'health', label: 'Health' },
            { value: 'jobs', label: 'Jobs' },
            { value: 'queue', label: 'Queue' },
          ]}
          onChange={setView}
        />
      </div>
      {view === 'jobs' ? (
        <Jobs repo={repo} />
      ) : view === 'queue' ? (
        <Queue repo={repo} runs={runs} />
      ) : runs.length === 0 ? (
        <Cell id="trends-empty" title="Trends" data={[]}>
          <NothingInRange
            title="No runs in this range"
            why="This repository has no run inside the selected time range and variables."
          />
        </Cell>
      ) : view === 'charts' ? (
        <Charts frame={frame} runs={runs} summary={summary} repo={repo} comparison={comparison} />
      ) : view === 'health' ? (
        <Reliability runs={runs} />
      ) : (
        <Workflows runs={runs} />
      )}
    </div>
  )
}
