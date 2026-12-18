import { useMemo, useState } from 'react'
import { useConfig } from '../../app/config'
import { timeLabel, useTimeRange } from '../../app/range'
import { duration, pct, usd } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Cell, Empty, ErrorState, Meter, Segmented, Skeleton, useFirstLoad } from '../../ui'
import { useRepoRuns } from './api'
import { bucketTime, Chart } from './charts'
import { bucketsFor, summarize, workflowStats, type Bucket, type Summary } from './derive'
import { Move } from './Move'
import './trends.css'

type View = 'charts' | 'workflows'

const count = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

type Metric = {
  id: string
  title: string
  meta: string
  info: string
  means: string
  good: string
}

const Caption = ({ means, good }: { means: string; good: string }) => (
  <p className="tr-caption">
    {means} <strong>Good:</strong> {good}
  </p>
)

const Waiting = ({ summary }: { summary: Summary }) => (
  <Empty title="No run has finished yet">
    {count(summary.runs, 'run is', 'runs are')} in this range and still running. This chart fills in as soon
    as one completes.
  </Empty>
)

const maxOf = (xs: (number | null)[]): number => Math.max(0, ...xs.map((x) => x ?? 0))

const Charts = ({ buckets, sizeMs, summary }: { buckets: Bucket[]; sizeMs: number; summary: Summary }) => {
  const counts = buckets.map((b) => b.runs)
  const p50 = buckets.map((b) => b.p50)
  const p95 = buckets.map((b) => b.p95)
  const queue = buckets.map((b) => b.queueP50)
  const rate = buckets.map((b) => (b.finished === 0 ? null : (100 * b.failed) / b.finished))
  const cost = buckets.map((b) => b.costUsd)
  const priced = cost.some((c) => c !== null)
  const metrics: Metric[] = [
    {
      id: 'trends-duration',
      title: 'Duration',
      meta: `p50 ${duration(summary.p50)} · p95 ${duration(summary.p95)}`,
      info: 'How long finished runs took in each interval. The strip at the bottom counts the runs of that interval.',
      means: 'p50 is the typical run, p95 is the slow tail that one in twenty runs reaches.',
      good: 'both lines flat and low. A p95 that climbs while p50 stays put means a few runs got very slow.',
    },
    {
      id: 'trends-failures',
      title: 'Failure rate',
      meta: `${pct(summary.failureRate, 0)} overall`,
      info: 'Failed and timed-out runs over finished runs in each interval. Cancelled runs are left out.',
      means: 'The share of finished runs that failed in each interval.',
      good: 'at or near 0%. A single spike is a bad commit; a steady climb is a flaky pipeline.',
    },
    {
      id: 'trends-queue',
      title: 'Queue time',
      meta: `p50 ${duration(summary.queueP50)}`,
      info: 'Median time a run waited for a runner before it started, per interval.',
      means: 'How long runs waited for a runner before any job started.',
      good: 'seconds. Minutes of waiting mean the runners are saturated or the queue is stuck.',
    },
    {
      id: 'trends-cost',
      title: 'Cost',
      meta: `${usd(summary.costUsd)} in range`,
      info: 'Estimated billed runner cost of the runs created in each interval, from list prices.',
      means: 'What the runs of each interval cost to run, from list prices.',
      good: 'steady. A step up right after a change usually means a new or slower job.',
    },
  ]
  return (
    <div className="tr-grid">
      {metrics.map((m) => (
        <Cell
          key={m.id}
          id={m.id}
          title={m.title}
          info={m.info}
          meta={m.meta}
          scroll
          data={buckets.map((b) => ({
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
          <div className="tr-metric">
            {m.id === 'trends-cost' && !priced ? (
              <Empty title="No priced runs">
                Cost needs a runner label with a known price. Set <code>cost.prices</code> in mitoshi.yaml for
                custom runners.
              </Empty>
            ) : summary.finished === 0 && m.id !== 'trends-cost' ? (
              <Waiting summary={summary} />
            ) : m.id === 'trends-duration' ? (
              <Chart
                label="Duration p50 and p95 per interval"
                buckets={buckets}
                sizeMs={sizeMs}
                max={maxOf(p95)}
                format={(v) => duration(v)}
                counts={counts}
                keys={[
                  { tone: 'p50', label: 'p50' },
                  { tone: 'p95', label: 'p95' },
                  { tone: 'count', label: 'runs' },
                ]}
                series={[
                  { id: 'p95', kind: 'line', tone: 'p95', values: p95, dashed: true },
                  { id: 'p50', kind: 'line', tone: 'p50', values: p50 },
                ]}
                tip={(b) =>
                  `${bucketTime(b, sizeMs)}: ${count(b.runs, 'run', 'runs')}, p50 ${duration(b.p50)}, p95 ${duration(b.p95)}`
                }
              />
            ) : m.id === 'trends-failures' ? (
              <Chart
                label="Failure rate per interval"
                buckets={buckets}
                sizeMs={sizeMs}
                max={100}
                format={(v) => `${Math.round(v)}%`}
                series={[{ id: 'rate', kind: 'bar', tone: 'failed', values: rate }]}
                tip={(b) =>
                  b.finished === 0
                    ? `${bucketTime(b, sizeMs)}: no finished runs`
                    : `${bucketTime(b, sizeMs)}: ${b.failed} of ${b.finished} failed`
                }
              />
            ) : m.id === 'trends-queue' ? (
              <Chart
                label="Median queue time per interval"
                buckets={buckets}
                sizeMs={sizeMs}
                max={maxOf(queue)}
                format={(v) => duration(v)}
                series={[{ id: 'queue', kind: 'line', tone: 'queue', values: queue }]}
                tip={(b) => `${bucketTime(b, sizeMs)}: queue p50 ${duration(b.queueP50)}`}
              />
            ) : (
              <Chart
                label="Cost per interval"
                buckets={buckets}
                sizeMs={sizeMs}
                max={maxOf(cost)}
                format={(v) => usd(v)}
                series={[{ id: 'cost', kind: 'bar', tone: 'cost', values: cost }]}
                tip={(b) => `${bucketTime(b, sizeMs)}: ${usd(b.costUsd)}`}
              />
            )}
            <Caption means={m.means} good={m.good} />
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
      meta={count(stats.length, 'workflow', 'workflows')}
      scroll
      data={stats}
    >
      {stats.length === 0 ? (
        <Empty title="No workflows in this range">Workflows appear here as soon as they run.</Empty>
      ) : (
        <>
          <div className="dt-wrap">
            <table className="dt">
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
                      <span className="dt-name" title={s.workflow}>
                        {s.workflow}
                      </span>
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
                    <td className="col-num mono">
                      {s.finished === 0 ? '–' : `${s.failed} of ${s.finished}`}
                    </td>
                    <td className="col-num">
                      <Move value={s.trendPct} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="tr-caption">
            The bar is the p95, the number beside it is p50 and p95. <strong>Good:</strong> a short bar and a
            move that is steady or pointing down.
          </p>
        </>
      )}
    </Cell>
  )
}

/** How a repository's duration, reliability, queue time and cost moved over the selected range. */
export const TrendsTab = ({ repo }: { repo: string }) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const [view, setView] = useState<View>('charts')
  const { data, runs, isLoading, isError, error, refetch } = useRepoRuns(repo)
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const { buckets, sizeMs } = useMemo(
    () => bucketsFor(runs, time, mode !== 'demo', Date.now()),
    [runs, time, mode],
  )

  if (isError && data === undefined)
    return (
      <Cell id="trends-error" title="Trends" body="chart">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  if (first)
    return (
      <Cell id="trends-loading" title="Trends" body="chart" data={[]}>
        <Skeleton lines={6} />
      </Cell>
    )
  return (
    <div className="tr-root">
      <div className="tr-bar">
        <p className="tr-count">
          <strong className="mono">{summary.runs}</strong> {summary.runs === 1 ? 'run' : 'runs'} in range
          <span className="muted">
            {' '}
            · {timeLabel(time).toLowerCase()} · {summary.finished} finished, {summary.failed} failed
            {summary.running > 0 ? `, ${summary.running} running` : ''}
          </span>
        </p>
        <Segmented
          label="Trends view"
          value={view}
          options={[
            { value: 'charts', label: 'Charts' },
            { value: 'workflows', label: 'Workflows' },
          ]}
          onChange={setView}
        />
      </div>
      {runs.length === 0 ? (
        <Cell id="trends-empty" title="Trends" data={[]}>
          <Empty title="No runs in this range">
            Widen the time range above, or clear the variables, to see this repository&apos;s history.
          </Empty>
        </Cell>
      ) : view === 'charts' ? (
        <Charts buckets={buckets} sizeMs={sizeMs} summary={summary} />
      ) : (
        <Workflows runs={runs} />
      )}
    </div>
  )
}
