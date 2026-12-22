import { useMemo } from 'react'
import { href } from '../../app/route'
import { useVariables, matchesRepo } from '../../app/variables'
import { duration, plural } from '../../lib/format'
import { Cell, ErrorState, RouteLink, Skeleton, Table, Th, useFirstLoad } from '../../ui'
import { OutcomesPanel } from '../shares/OutcomesPanel'
import { FailureSourcesPanel } from '../shares/FailureSourcesPanel'
import { DurationDistribution } from './DurationDistribution'
import { DurationChart, FailureRateChart, RunsChart, WaitChart } from '../trends/parts'
import { useOverview } from './api'
import { SlowAndFragile } from '../repos/RepoCharts'
import { RepoSummary } from '../repos/RepoSummary'
import type { RepoCardData } from './types'
import { NoFollowedRepos, NothingInRange } from '../onboarding/empty'
import { Held } from './Held'
import { NeedsAttention } from './NeedsAttention'
import type { HomeView } from './OverviewPage'
import { SlowestWorkflows } from './SlowestWorkflows'
import { useFleetView, type FleetView } from './useFleetView'
import { WhenRunsStart } from './WhenRunsStart'

const rank: Record<RepoCardData['health'], number> = { failing: 0, warn: 1, unknown: 2, ok: 3 }

/** How many repositories the home shows; the rest live on the Repositories page. */
export const HOME_HEALTH_LIMIT = 50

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

/** The repositories that need a look, worst health first; past fifty the rest are one click away. */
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
      size="fill"
      stale={isError && data !== undefined}
      title="Health by repository"
      info="The repositories that need a look: worst health first, then the busiest and most recent, fifty at most. Repositories that never ran come last. All of them are on the Repositories page. Failed counts the last 24 hours; success the last 7 days."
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

const RepoDurations = () => {
  const { data, isLoading } = useOverview()
  const loading = useFirstLoad(isLoading, data !== undefined)
  const vars = useVariables()
  const cards = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  return <SlowAndFragile cards={cards} window={data?.window} loading={loading} />
}

const noneFinished = (
  <NothingInRange
    title="No finished runs"
    why="Choose a wider time range or wait for a workflow to finish."
  />
)

/** Every run of the range by the interval it started in and how it ended. */
const FleetRuns = ({ fleet }: { fleet: FleetView }) => (
  <Cell
    id="home-runs"
    body="chart"
    size="fill"
    stale={fleet.stale}
    title="Runs by result"
    meta={fleet.first || fleet.runs.length === 0 ? undefined : plural(fleet.runs.length, 'run')}
    info="Runs by the interval they started in, stacked by how they ended. Failures stand on the baseline, so their heights compare. Failed includes timed-out runs."
    data={fleet.frame.buckets}
  >
    <Held fleet={fleet}>
      {fleet.runs.length === 0 ? (
        <NothingInRange
          title="No runs in this range"
          why="Runs appear here as soon as a workflow starts inside the selected time range."
        />
      ) : (
        <div className="hm-chart">
          <RunsChart frame={fleet.frame} runs={fleet.runs} />
        </div>
      )}
    </Held>
  </Cell>
)

/** The median duration per interval with its band up to the p95. */
const FleetTiming = ({ fleet: { summary, frame, ...fleet } }: { fleet: FleetView }) => (
  <Cell
    id="home-duration"
    body="chart"
    size="fill"
    stale={fleet.stale}
    title="Run duration"
    meta={
      fleet.first || !summary.finished
        ? undefined
        : `p50 ${duration(summary.p50)} · p95 ${duration(summary.p95)}`
    }
    info="Elapsed time by start interval: the line is the median and the band reaches up to the 95th percentile. With fewer than 20 finished runs the 95th percentile is the slowest run."
    data={frame.buckets}
  >
    <Held fleet={fleet}>
      {summary.finished === 0 ? (
        noneFinished
      ) : (
        <div className="hm-chart">
          <DurationChart frame={frame} summary={summary} />
        </div>
      )}
    </Held>
  </Cell>
)

/** The share of finished runs that failed, per interval. */
const FleetFailureRate = ({ fleet: { summary, frame, ...fleet } }: { fleet: FleetView }) => (
  <Cell
    id="home-failure-rate"
    body="chart"
    size="fill"
    stale={fleet.stale}
    title="Failure rate"
    meta={
      fleet.first || !summary.finished
        ? undefined
        : `${summary.failed} of ${plural(summary.finished, 'finished run')} failed`
    }
    info="Failed and timed-out runs as a share of finished runs per interval. Cancelled and skipped runs are excluded."
    data={frame.buckets}
  >
    <Held fleet={fleet}>
      {summary.finished === 0 ? (
        noneFinished
      ) : (
        <div className="hm-chart">
          <FailureRateChart frame={frame} summary={summary} />
        </div>
      )}
    </Held>
  </Cell>
)

/** The median time runs waited for a runner, per interval. */
const FleetWait = ({ fleet }: { fleet: FleetView }) => {
  const { summary, frame } = fleet
  return (
    <Cell
      id="home-wait"
      body="chart"
      size="fill"
      stale={fleet.stale}
      title="Queue wait"
      meta={fleet.first || summary.queueP50 === null ? undefined : `median ${duration(summary.queueP50)}`}
      info="Median time the runs of each interval waited for a runner. Runs without a reported wait are left out."
      data={frame.buckets}
    >
      <Held fleet={fleet}>
        {summary.queueP50 === null ? (
          <NothingInRange
            title="No wait was reported"
            why="The wait shows once the jobs of a finished run were read."
          />
        ) : (
          <div className="hm-chart">
            <WaitChart frame={frame} />
          </div>
        )}
      </Held>
    </Cell>
  )
}

/** The panels of one tab of the home; each tab fits one screen and a long list scrolls inside its panel. */
export const FleetPanels = ({ view }: { view: Exclude<HomeView, 'dashboard'> }) => {
  const fleet = useFleetView()
  const { runs, first, stale, failure } = fleet
  const split = { size: 'fill', runs, loading: first, stale, error: failure } as const
  if (view === 'overview')
    return (
      <div className="home-board is-overview">
        <NeedsAttention fleet={fleet} />
        <FleetRuns fleet={fleet} />
      </div>
    )
  if (view === 'trends')
    return (
      <div className="home-board is-quad">
        <FleetRuns fleet={fleet} />
        <FleetFailureRate fleet={fleet} />
        <FleetTiming fleet={fleet} />
        <FleetWait fleet={fleet} />
      </div>
    )
  if (view === 'health')
    return (
      <div className="home-board is-health">
        <HealthByRepo />
        <RepoDurations />
        <SlowestWorkflows fleet={fleet} />
      </div>
    )
  return (
    <div className="home-board is-breakdown">
      <OutcomesPanel id="home-outcomes" {...split} />
      <FailureSourcesPanel id="home-failure-sources" {...split} />
      <DurationDistribution id="home-duration-bands" {...split} />
      <WhenRunsStart fleet={fleet} />
    </div>
  )
}
