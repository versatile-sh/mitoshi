import { useTrendsQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { inTimeRange, timeQuery, useTimeRange } from '../../app/range'
import { useChartSource } from '../../lib/chart/source'
import { duration } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runIdLabel } from '../../lib/runName'
import { median } from '../../lib/stats'
import { hasFailedConclusion, isFailedConclusion } from '../../model/conclusion'
import type { RunSummary, TrendPoint } from '../../model/types'
import { Cell, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { NoHistory } from '../onboarding/empty'
import '../run/parts.css'

const H = 120

/** Duration of the latest completed runs of a repository, from the trend endpoint or, when it has none, the runs already loaded. */
export const TrendPanel = ({ repo, runs }: { repo: string; runs: RunSummary[] }) => {
  const time = useTimeRange()
  const { mode } = useConfig()
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = useTrendsQuery(
    { repo, ...timeQuery(time) },
    { skip: !repo },
  )
  const held: TrendPoint[] = runs
    .filter((r) => r.status === 'completed')
    .toSorted((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at))
    .map((r) => ({
      run_id: r.id,
      created_at: r.created_at,
      duration_s: r.duration_s,
      conclusion: r.conclusion ?? '',
    }))
  const first = useFirstLoad(isLoading, data !== undefined)
  const points = (data && data.length > 0 ? data : held).slice(-24)
  const max = Math.max(1, ...points.map((p) => p.duration_s))
  const p50 = median(points.map((p) => p.duration_s))
  const done = runs.filter((r) => r.status === 'completed')
  const inRange =
    mode === 'demo' ? done.length : done.filter((r) => inTimeRange(r.created_at, time, now)).length
  const failed = done.filter(hasFailedConclusion).length
  const findings = runs.reduce((n, r) => n + r.findings, 0)
  const w = Math.max(1, points.length)
  const figure = useChartSource(() => ({
    label: 'Run durations',
    columns: [
      { label: 'Run', kind: 'text' },
      { label: 'Started', kind: 'time' },
      { label: 'Duration', kind: 'seconds' },
      { label: 'Result', kind: 'text' },
    ],
    rows: points.map((p) => [runIdLabel(p.run_id), Date.parse(p.created_at), p.duration_s, p.conclusion]),
  }))

  return (
    <Cell
      id={`trend-${repo.replaceAll('/', '-')}`}
      body="chart"
      stale={isError && data !== undefined}
      title="Trend"
      meta={points.length ? `last ${points.length} runs` : undefined}
    >
      {first ? (
        <Skeleton lines={4} />
      ) : isError && points.length === 0 ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : points.length === 0 ? (
        <NoHistory
          repo={repo}
          listed={runs.length}
          completed={done.length}
          inRange={inRange}
          newest={runs[0]}
        />
      ) : (
        <div className="trend">
          <figure ref={figure} className="trend-chart">
            <svg
              viewBox={`0 0 ${w * 10} ${H}`}
              preserveAspectRatio="none"
              role="img"
              aria-label={`Run durations, median ${duration(p50)}`}
            >
              {points.map((p, i) => {
                const h = Math.max(2, (p.duration_s / max) * (H - 8))
                const tone = isFailedConclusion(p.conclusion)
                  ? 'bar-fail'
                  : p.conclusion === 'in_progress'
                    ? 'bar-live'
                    : p.duration_s > p50 * 1.1
                      ? 'bar-slow'
                      : 'bar-ok'
                return (
                  <rect
                    key={p.run_id}
                    className={tone}
                    x={i * 10 + 1.5}
                    y={H - h}
                    width={7}
                    height={h}
                    rx={1}
                  >
                    <title>
                      {runIdLabel(p.run_id)}: {duration(p.duration_s)} ({p.conclusion})
                    </title>
                  </rect>
                )
              })}
              <line
                className="trend-median"
                x1={0}
                x2={w * 10}
                y1={H - (p50 / max) * (H - 8)}
                y2={H - (p50 / max) * (H - 8)}
              />
            </svg>
            <figcaption className="trend-legend">
              <span>
                <i className="swatch swatch-median" /> median {duration(p50)}
              </span>
              <span>
                <i className="swatch swatch-slow" /> over +10%
              </span>
              <span>
                <i className="swatch swatch-fail" /> failed
              </span>
            </figcaption>
          </figure>
          <dl className="trend-stats">
            <div>
              <dt>Median</dt>
              <dd className="mono">{duration(p50)}</dd>
            </div>
            <div>
              <dt>Failure rate</dt>
              <dd className="mono">{done.length ? `${Math.round((100 * failed) / done.length)}%` : '–'}</dd>
            </div>
            <div>
              <dt>Open findings</dt>
              <dd className="mono">{findings}</dd>
            </div>
          </dl>
        </div>
      )}
    </Cell>
  )
}
