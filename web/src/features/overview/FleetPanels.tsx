import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { timeLabel, useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { useVariables, matchesRepo } from '../../app/variables'
import { pct } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Cell, ErrorState, RouteLink, Skeleton, useFirstLoad } from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { bucketsFor, summarize } from '../trends/derive'
import { FailureRateChart, Note } from '../trends/parts'
import { useOverview } from './api'
import { RepoSummary } from '../repos/RepoSummary'
import type { RepoCardData } from './types'
import { NoFollowedRepos, NothingInRange } from '../onboarding/empty'

const rank: Record<RepoCardData['health'], number> = { failing: 0, warn: 1, unknown: 2, ok: 3 }

/** One card per followed repository, worst health first; each opens the repository. */
export const HealthByRepo = () => {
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
      actions={<RouteLink to={href({ name: 'repos' })}>All repositories</RouteLink>}
      scroll
      data={repos}
    >
      {first ? (
        <Skeleton lines={6} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : repos.length === 0 ? (
        <NoFollowedRepos />
      ) : (
        <div className="repo-grid">
          {repos.map((r) => (
            <RepoSummary key={r.repo} card={r} layout="card" />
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
  const now = useNow(60_000)
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const frame = useMemo(() => bucketsFor(runs, time, mode !== 'demo', now), [runs, time, mode, now])
  return (
    <Cell
      id="home-failure-rate"
      body="chart"
      stale={isError && data !== undefined}
      title="Failure rate"
      info="Failed and timed-out runs over finished runs of every followed repository, per interval of the selected range. Cancelled runs are left out."
      meta={`${pct(summary.failureRate, 0)} over ${timeLabel(time).toLowerCase()}`}
      data={frame.buckets.map((b) => ({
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
        <NothingInRange
          title="No finished runs in this range"
          why="The rate appears once a run finishes inside the selected time range."
        />
      ) : (
        <div className="tr-metric">
          <FailureRateChart frame={frame} />
          <Note
            means="The share of finished runs that failed, across all repositories."
            good="At or near 0%. A spike is one bad commit; a steady climb is a flaky pipeline."
          />
        </div>
      )}
    </Cell>
  )
}
