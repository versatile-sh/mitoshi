import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { timeLabel, useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { useVariables, matchesRepo } from '../../app/variables'
import { duration, pct } from '../../lib/format'
import { Cell, Empty, ErrorState, Skeleton, Sparkline, useFirstLoad } from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { Chart, bucketTime } from '../trends/charts'
import { bucketsFor, summarize } from '../trends/derive'
import { useOverview } from './api'
import { sparkLabel, sparkTone } from './derive'
import { HealthDot, healthText, P50Trend, rateTone } from './RepoCard'
import type { RepoCardData } from './types'

const rank: Record<RepoCardData['health'], number> = { failing: 0, warn: 1, unknown: 2, ok: 3 }

const RepoTile = ({ card }: { card: RepoCardData }) => {
  const at = card.repo.indexOf('/')
  return (
    <a
      className="home-repo"
      href={href({ name: 'repo', repo: card.repo, tab: 'overview' })}
      title={`${card.repo}: ${healthText[card.health].label}`}
    >
      <span className="home-repo-head">
        <HealthDot health={card.health} />
        <span className="home-repo-name">
          <span className="dt-owner">{card.repo.slice(0, at + 1)}</span>
          {card.repo.slice(at + 1)}
        </span>
      </span>
      <span className="home-repo-stats">
        <span className={`mono repo-rate ${rateTone(card.success_rate_7d)}`} title="Success rate over 7 days">
          {pct(card.success_rate_7d)}
        </span>
        <span className="mono" title="Median duration over 7 days">
          {duration(card.p50_duration_s)}
          <P50Trend pct={card.p50_trend_pct} />
        </span>
        <span
          className={card.failed_24h > 0 ? 'mono repo-bad' : 'mono muted'}
          title="Failed in the last 24 hours"
        >
          {card.failed_24h} failed
        </span>
      </span>
      {card.sparkline.length > 0 ? (
        <span className="home-repo-spark">
          <Sparkline
            label={`Last ${card.sparkline.length} runs of ${card.repo}`}
            points={card.sparkline.map((p) => ({
              value: p.duration_s,
              tone: sparkTone(p.conclusion),
              label: sparkLabel(p),
            }))}
          />
        </span>
      ) : (
        <span className="muted home-repo-spark">No runs yet</span>
      )}
    </a>
  )
}

/** One tile per followed repository, worst health first; each opens the repository. */
export const RepoHealth = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const vars = useVariables()
  const repos = useMemo(
    () =>
      (data?.repos ?? [])
        .filter((r) => matchesRepo(r.repo, vars))
        .toSorted((a, b) => rank[a.health] - rank[b.health] || a.repo.localeCompare(b.repo)),
    [data, vars],
  )
  return (
    <Cell
      id="home-health"
      body="list"
      stale={isError && data !== undefined}
      title="Health by repository"
      info="Every followed repository with its success rate and median duration over 7 days, failures of the last 24 hours and its recent runs. Worst health first. Select one to open it."
      meta={data ? `${repos.length} repositories` : undefined}
      actions={<a href={href({ name: 'repos' })}>All repositories</a>}
      scroll
      data={repos}
    >
      {first ? (
        <Skeleton lines={6} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : repos.length === 0 ? (
        <Empty title="No repository followed yet">
          Start the server with <code>mitoshi serve --repo owner/name</code> and its health shows up here.
        </Empty>
      ) : (
        <div className="home-repos">
          {repos.map((r) => (
            <RepoTile key={r.repo} card={r} />
          ))}
        </div>
      )}
    </Cell>
  )
}

/** Failure rate of every followed repository together, per interval of the selected range. */
export const FleetFailureRate = () => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const { buckets, sizeMs } = useMemo(
    () => bucketsFor(runs, time, mode !== 'demo', Date.now()),
    [runs, time, mode],
  )
  const rate = buckets.map((b) => (b.finished === 0 ? null : (100 * b.failed) / b.finished))
  return (
    <Cell
      id="home-failure-rate"
      body="chart"
      stale={isError && data !== undefined}
      title="Failure rate"
      info="Failed and timed-out runs over finished runs of every followed repository, per interval of the selected range. Cancelled runs are left out."
      meta={`${pct(summary.failureRate, 0)} over ${timeLabel(time).toLowerCase()}`}
      scroll
      data={buckets.map((b) => ({
        from: new Date(b.start).toISOString(),
        runs: b.runs,
        finished: b.finished,
        failed: b.failed,
      }))}
    >
      {first ? (
        <Skeleton lines={5} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : summary.finished === 0 ? (
        <Empty title="No finished runs in this range">
          The rate appears once a run finishes. Widen the time range above to look further back.
        </Empty>
      ) : (
        <div className="home-chart">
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
          <p className="tr-caption">
            The share of finished runs that failed, across all repositories. <strong>Good:</strong> at or near
            0%. A spike is one bad commit; a steady climb is a flaky pipeline.
          </p>
        </div>
      )}
    </Cell>
  )
}
