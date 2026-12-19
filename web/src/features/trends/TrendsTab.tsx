import { useMemo, useState, type ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { timeLabel, useTimeRange } from '../../app/range'
import { dateTime, duration, pct, plural, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Cell, Delta, ErrorState, Meter, Segmented, Skeleton, Table, useFirstLoad } from '../../ui'
import { ExportsBanner } from '../exports/ExportsBanner'
import { ClipText } from '../fleet/ClipText'
import { RUN_LIMIT, useRepoRuns } from './api'
import { FEW_RUNS } from '../../lib/chart/chartKit'
import { Chart, ChartKey, type Key, type Series } from './charts'
import { overlayValues } from './compare'
import { Jobs } from './Jobs'
import { Queue } from './Queue'
import { FailureRateChart, Note, previousSeries } from './parts'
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
    action={routeAction({ name: 'repo', repo, tab: 'pipelines' }, 'Watch the running runs')}
  />
)

type Metric = {
  id: string
  title: string
  meta: ReactNode
  info: string
  means: string
  good: string
  wide?: boolean
  needsFinished: boolean
  chart: ReactNode
}

const runsLine = (b: Bucket): string => plural(b.runs, 'run', 'runs')

const line = (
  id: string,
  tone: Series['tone'],
  label: string,
  values: (number | null)[],
  extra: Partial<Series> = {},
): Series => ({ id, kind: 'line', tone, label, values, format: (v) => duration(v), ...extra })
const bars = (
  id: string,
  tone: Series['tone'],
  label: string,
  values: (number | null)[],
  format: (v: number) => string,
): Series => ({ id, kind: 'bar', tone, label, values, format })

type Overlay = {
  summary: Summary
  runs: (number | null)[]
  p50: (number | null)[]
  p95: (number | null)[]
  failure: (number | null)[]
}

const failureOf = (b: Bucket): number | null => (b.finished === 0 ? null : (100 * b.failed) / b.finished)

const overlayOf = (frame: Frame, comparison: Comparison): Overlay | null => {
  if (comparison.state !== 'ready') return null
  const over = (pick: (b: Bucket) => number | null) =>
    overlayValues(frame.buckets, comparison.buckets, comparison.shiftMs, pick)
  return {
    summary: comparison.summary,
    runs: over((b) => b.runs),
    p50: over((b) => b.p50),
    p95: over((b) => b.p95),
    failure: over(failureOf),
  }
}

const previousKey = (tone: Series['tone'], value: string): Key => ({
  tone,
  label: 'previous period',
  dashed: true,
  previous: true,
  value,
})

const metricsOf = (frame: Frame, summary: Summary, over: Overlay | null): Metric[] => {
  const { buckets } = frame
  return [
    {
      id: 'trends-runs',
      title: 'Runs',
      meta: over ? (
        <ChartKey
          items={[
            { tone: 'count', label: 'runs', kind: 'bar', value: String(summary.runs) },
            previousKey('count', String(over.summary.runs)),
          ]}
        />
      ) : (
        `${summary.runs} in range`
      ),
      info: 'How many runs were created in each interval, including runs still going and cancelled ones.',
      means: 'The activity behind the other charts: how many runs each interval holds.',
      good: 'Enough runs per interval to trust the charts below. A few runs make a percentile jump.',
      wide: true,
      needsFinished: false,
      chart: (
        <Chart
          label="Runs per interval"
          frame={frame}
          axis="count"
          series={[
            bars(
              'runs',
              'count',
              'runs',
              buckets.map((b) => b.runs),
              (v) => String(v),
            ),
            ...(over ? [previousSeries('runs-previous', 'count', 'previous period', over.runs, String)] : []),
          ]}
          detail={(b) => (b.runs === 0 ? null : `${b.finished} finished, ${b.failed} failed`)}
          vacant={() => 'No run started in this interval'}
        />
      ),
    },
    {
      id: 'trends-duration',
      title: 'Duration',
      meta: (
        <ChartKey
          items={[
            { tone: 'p50', label: 'p50', value: duration(summary.p50) },
            { tone: 'p95', label: 'p95', value: duration(summary.p95), dashed: true },
            ...(over ? [previousKey('p50', duration(over.summary.p50))] : []),
          ]}
        />
      ),
      info: 'How long finished runs took in each interval: the median (p50) and the slow tail (p95).',
      means: 'p50 is the typical run. p95 is the slow tail that one run in twenty reaches.',
      good: 'Both lines flat and low. A p95 that climbs while p50 holds means a few runs got very slow.',
      needsFinished: true,
      chart: (
        <Chart
          label="Duration p50 and p95 per interval"
          frame={frame}
          axis="seconds"
          series={[
            line(
              'p95',
              'p95',
              'p95',
              buckets.map((b) => b.p95),
              { dashed: true },
            ),
            line(
              'p50',
              'p50',
              'p50',
              buckets.map((b) => b.p50),
            ),
            ...(over
              ? [
                  previousSeries('p95-previous', 'p95', 'p95 previous', over.p95, (v) => duration(v)),
                  previousSeries('p50-previous', 'p50', 'p50 previous', over.p50, (v) => duration(v)),
                ]
              : []),
          ]}
          detail={(b) =>
            b.finished === 0
              ? runsLine(b)
              : b.finished < FEW_RUNS
                ? `${plural(b.finished, 'finished run', 'finished runs')}. With under ${FEW_RUNS}, p95 is the slowest one.`
                : plural(b.finished, 'finished run', 'finished runs')
          }
          vacant={(b) => (b.runs === 0 ? 'No run in this interval' : 'No run finished in this interval')}
        />
      ),
    },
    {
      id: 'trends-failures',
      title: 'Failure rate',
      meta: over ? (
        <ChartKey
          items={[
            { tone: 'failed', label: 'failure rate', kind: 'bar', value: pct(summary.failureRate, 0) },
            previousKey('failed', pct(over.summary.failureRate, 0)),
          ]}
        />
      ) : (
        `${pct(summary.failureRate, 0)} overall`
      ),
      info: 'Failed and timed-out runs over finished runs in each interval. Cancelled runs are left out.',
      means: 'The share of finished runs that failed in each interval.',
      good: 'At or near 0%. A single spike is a bad commit; a steady climb is a flaky pipeline.',
      needsFinished: true,
      chart: <FailureRateChart frame={frame} {...(over ? { previous: over.failure } : {})} />,
    },
    {
      id: 'trends-queue',
      title: 'Queue time',
      meta: `p50 ${duration(summary.queueP50)}`,
      info: 'Median time a run waited for a runner before it started, per interval.',
      means: 'How long runs waited for a runner before any job started.',
      good: 'Seconds. Minutes of waiting mean the runners are saturated or the queue is stuck.',
      needsFinished: true,
      chart: (
        <Chart
          label="Median queue time per interval"
          frame={frame}
          axis="seconds"
          series={[
            line(
              'queue',
              'queue',
              'queue p50',
              buckets.map((b) => b.queueP50),
            ),
          ]}
          detail={(b) => (b.runs === 0 ? null : runsLine(b))}
          vacant={(b) => (b.runs === 0 ? 'No run in this interval' : 'No queue time measured')}
        />
      ),
    },
    {
      id: 'trends-cost',
      title: 'Cost',
      meta: `${usd(summary.costUsd)} in range`,
      info: 'Estimated billed runner cost of the runs created in each interval, from list prices.',
      means: 'What the runs of each interval cost to run, from list prices.',
      good: 'Steady. A step up right after a change usually means a new or slower job.',
      needsFinished: false,
      chart: (
        <Chart
          label="Cost per interval"
          frame={frame}
          axis="usd"
          series={[
            bars(
              'cost',
              'cost',
              'cost',
              buckets.map((b) => b.costUsd),
              (v) => usd(v),
            ),
          ]}
          detail={(b) => (b.runs === 0 ? null : runsLine(b))}
          vacant={(b) => (b.runs === 0 ? 'No run in this interval' : 'No priced run in this interval')}
        />
      ),
    },
  ]
}

const Charts = ({
  frame,
  summary,
  repo,
  comparison,
}: {
  frame: Frame
  summary: Summary
  repo: string
  comparison: Comparison
}) => {
  const priced = frame.buckets.some((b) => b.costUsd !== null)
  const metrics = metricsOf(frame, summary, overlayOf(frame, comparison))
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
            <Note means={m.means} good={m.good} />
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

/** How a repository's duration, reliability, queue time and cost moved over the selected range, with its jobs, runners and default-branch health. */
export const TrendsTab = ({ repo }: { repo: string }) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(60_000)
  const [view, setView] = useState<View>('charts')
  const { data, runs, held, isLoading, isError, error, refetch } = useRepoRuns(repo)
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
        <Queue repo={repo} />
      ) : runs.length === 0 ? (
        <Cell id="trends-empty" title="Trends" data={[]}>
          <NothingInRange
            title="No runs in this range"
            why="This repository has no run inside the selected time range and variables."
          />
        </Cell>
      ) : view === 'charts' ? (
        <Charts frame={frame} summary={summary} repo={repo} comparison={comparison} />
      ) : view === 'health' ? (
        <Reliability runs={runs} />
      ) : (
        <Workflows runs={runs} />
      )}
    </div>
  )
}
