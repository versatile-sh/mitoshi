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

/** How many repositories the home shows; the rest live on the Repositories page. */
export const HOME_HEALTH_LIMIT = 6

const lastAt = (r: RepoCardData): number => (r.last_run ? Date.parse(r.last_run.created_at) || 0 : 0)
const busy = (r: RepoCardData): number => r.running + r.queued
const neverRan = (r: RepoCardData): boolean => !r.last_run && r.sparkline.length === 0

/** Repositories worth a card on the home: worst health first, then the busiest and most recent; repositories that never ran come last. */
export const homeHealth = (repos: readonly RepoCardData[], limit = HOME_HEALTH_LIMIT): RepoCardData[] =>
  repos
    .toSorted(
      (a, b) =>
        Number(neverRan(a)) - Number(neverRan(b)) ||
        rank[a.health] - rank[b.health] ||
        busy(b) - busy(a) ||
        b.failed_24h - a.failed_24h ||
        lastAt(b) - lastAt(a) ||
        a.repo.localeCompare(b.repo),
    )
    .slice(0, limit)

/** The repositories that need a look, worst health first, capped at six; the rest are one click away. */
export const HealthByRepo = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const vars = useVariables()
  const all = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const repos = useMemo(() => homeHealth(all), [all])
  return (
    <Cell
      id="home-health"
      body="list"
      stale={isError && data !== undefined}
      title="Health by repository"
      info="The six repositories that need a look: worst health first, then the busiest and most recent. Repositories that never ran come last. All of them are on the Repositories page."
      meta={
        data
          ? all.length > repos.length
            ? `${repos.length} of ${all.length}`
            : `${all.length} repositories`
          : undefined
      }
      actions={<RouteLink to={href({ name: 'repos' })}>All repositories</RouteLink>}
      scroll
      data={repos}
    >
      {first ? (
        <Skeleton lines={6} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : all.length === 0 ? (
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
