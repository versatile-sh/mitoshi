import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { useVariables, matchesRepo } from '../../app/variables'
import { duration, plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Cell, ErrorState, RouteLink, Skeleton, Table, Th, useFirstLoad } from '../../ui'
import { OutcomesPanel } from '../shares/OutcomesPanel'
import { useFleetRuns } from '../fleet/api'
import { FailureSourcesPanel } from '../shares/FailureSourcesPanel'
import { bucketsFor, summarize } from '../trends/derive'
import { Chart, ChartKey } from '../trends/charts'
import { DurationDistribution } from './DurationDistribution'
import { FailureRateChart } from '../trends/parts'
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

/** Repositories worth a card on the home: worst health first, then the most recent run; repositories that never ran come last. */
export const homeHealth = (repos: readonly RepoCardData[], limit = HOME_HEALTH_LIMIT): RepoCardData[] =>
  repos
    .toSorted(
      (a, b) =>
        Number(neverRan(a)) - Number(neverRan(b)) ||
        rank[a.health] - rank[b.health] ||
        lastAt(b) - lastAt(a) ||
        busy(b) - busy(a) ||
        b.failed_24h - a.failed_24h ||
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
      info="The six repositories that need a look: worst health first, then the busiest and most recent. Repositories that never ran come last. All of them are on the Repositories page. Failed counts the last 24 hours; success the last 7 days."
      meta={
        data
          ? all.length > repos.length
            ? `${repos.length} of ${all.length}`
            : plural(all.length, 'repository', 'repositories')
          : undefined
      }
      actions={<RouteLink to={href({ name: 'repos' })}>All repositories</RouteLink>}
      data={repos}
    >
      {first ? (
        <Skeleton lines={6} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : all.length === 0 ? (
        <NoFollowedRepos />
      ) : (
        <Table className="hm-table" label="Repositories by health">
          <thead>
            <tr>
              <Th>Repository</Th>
              <Th num className="hm-w-count hm-runs" tip="Runs created in the selected time range">
                Runs
              </Th>
              <Th num className="hm-w-fail" tip="Runs that failed or timed out in the last 24 hours">
                Failed 24h
              </Th>
              <Th num className="hm-w-rate" tip="Share of finished runs that passed in the last 7 days">
                Pass 7d
              </Th>
              <Th num className="hm-w-time hm-opt" tip="Median run duration over the last 7 days">
                p50 7d
              </Th>
              <Th
                className="hm-w-spark hm-opt"
                tip="One bar per run, oldest to newest. Height is duration, colour is the outcome."
              >
                Last 20
              </Th>
              <Th num className="hm-w-age" tip="How long ago the latest run started">
                Last
              </Th>
            </tr>
          </thead>
          <tbody>
            {repos.map((r) => (
              <RepoSummary key={r.repo} card={r} layout="compact" />
            ))}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}

const FleetHistory = ({ timing }: { timing: boolean }) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(60_000)
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const frame = useMemo(() => bucketsFor(runs, time, mode !== 'demo', now), [runs, time, mode, now])
  const { buckets } = frame
  const series = [
    { tone: 'p95', label: 'p95', value: duration(summary.p95), kind: 'bar' },
    { tone: 'p50', label: 'Median', value: duration(summary.p50), kind: 'bar' },
  ] as const
  return (
    <Cell
      id={timing ? 'home-duration' : 'home-failure-rate'}
      body="chart"
      stale={isError && data !== undefined}
      title={timing ? 'Run duration' : 'Failure rate'}
      meta={
        first || !summary.finished ? undefined : timing ? (
          <ChartKey items={[...series]} />
        ) : (
          `${summary.failed} of ${summary.finished} finished runs failed`
        )
      }
      info={
        timing
          ? 'Elapsed time by start interval: the solid column is the median, the lighter column above it the 95th percentile. With fewer than 20 finished runs the 95th percentile is the slowest run.'
          : 'Failed and timed-out runs as a share of finished runs per interval. Cancelled and skipped runs are excluded.'
      }
      data={buckets}
    >
      {first ? (
        <Skeleton lines={5} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : summary.finished === 0 ? (
        <NothingInRange
          title="No finished runs"
          why="Choose a wider time range or wait for a workflow to finish."
        />
      ) : (
        <div className="hm-chart">
          {timing ? (
            <Chart
              frame={frame}
              label="Median and p95 run duration over time"
              axis="seconds"
              series={series.map(({ tone, label }) => ({
                id: tone,
                kind: 'bar',
                tone,
                label,
                values: buckets.map((b) => b[tone]),
                format: duration,
              }))}
              detail={(b) => plural(b.finished, 'finished run')}
              vacant={() => 'No finished runs in this interval'}
            />
          ) : (
            <FailureRateChart frame={frame} />
          )}
        </div>
      )}
    </Cell>
  )
}

export const FleetTiming = () => <FleetHistory timing />
export const FleetFailureRate = () => <FleetHistory timing={false} />

export const FleetDistribution = () => {
  const { data, runs, isLoading, isError } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  return <DurationDistribution id="home-duration-bands" runs={runs} loading={first} stale={isError} />
}

/** How the runs of every followed repository ended, as a donut. */
export const FleetOutcomes = () => {
  const { data, runs, isLoading, isError } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  return (
    <OutcomesPanel id="home-outcomes" runs={runs} loading={first} stale={isError && data !== undefined} />
  )
}

/** Where the failed runs of the range come from, repository by repository. */
export const FleetFailureSources = () => {
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  return (
    <FailureSourcesPanel
      id="home-failure-sources"
      runs={runs}
      loading={first}
      stale={isError && data !== undefined}
      error={isError && data === undefined ? { error, retry: () => void refetch() } : null}
    />
  )
}
