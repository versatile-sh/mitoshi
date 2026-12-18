import { useTrendsQuery } from '../../api/api'
import { timeQuery, useTimeRange } from '../../app/range'
import { duration } from '../../lib/format'
import type { RunSummary, TrendPoint } from '../../model/types'
import { Cell, Empty, ErrorState, Skeleton } from '../../ui'

const H = 120

/** Duration of the latest completed runs of a repository, from the trend endpoint or, when it has none, the runs already loaded. */
export const TrendPanel = ({ repo, runs }: { repo: string; runs: RunSummary[] }) => {
  const time = useTimeRange()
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
  const points = (data && data.length > 0 ? data : held).slice(-24)
  const max = Math.max(1, ...points.map((p) => p.duration_s))
  const sorted = points.map((p) => p.duration_s).toSorted((a, b) => a - b)
  const p50 = sorted.length ? (sorted[Math.floor((sorted.length - 1) / 2)] ?? 0) : 0
  const done = runs.filter((r) => r.status === 'completed')
  const failed = done.filter((r) => r.conclusion === 'failure' || r.conclusion === 'timed_out').length
  const findings = runs.reduce((n, r) => n + r.findings, 0)
  const w = Math.max(1, points.length)

  return (
    <Cell
      id={`trend-${repo.replaceAll('/', '-')}`}
      title="Trend"
      meta={points.length ? `last ${points.length} runs` : undefined}
    >
      {isLoading ? (
        <Skeleton lines={4} />
      ) : isError && points.length === 0 ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : points.length === 0 ? (
        <Empty title="No history yet">Duration trends appear after a few completed runs.</Empty>
      ) : (
        <div className="trend">
          <figure className="trend-chart">
            <svg
              viewBox={`0 0 ${w * 10} ${H}`}
              preserveAspectRatio="none"
              role="img"
              aria-label={`Run durations, median ${duration(p50)}`}
            >
              {points.map((p, i) => {
                const h = Math.max(2, (p.duration_s / max) * (H - 8))
                const tone =
                  p.conclusion === 'failure'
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
                      #{p.run_id}: {duration(p.duration_s)} ({p.conclusion})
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
