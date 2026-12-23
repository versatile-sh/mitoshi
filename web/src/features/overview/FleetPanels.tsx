import { useMemo } from 'react'
import { matchesRepo, useVariables } from '../../app/variables'
import { duration, plural } from '../../lib/format'
import { failedOf } from '../../lib/rates'
import { Cell, useFirstLoad } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { SlowAndFragile } from '../repos/RepoCharts'
import { DurationChart, FailureRateChart, RunsChart, WaitChart } from '../trends/parts'
import { useOverview } from './api'
import { DurationDistribution } from './DurationDistribution'
import { HealthByRepo } from './HealthByRepo'
import { Held } from './Held'
import { NeedsAttention } from './NeedsAttention'
import type { HomeView } from './OverviewPage'
import { RunsByWorkflow } from './RunsByWorkflow'
import { SlowestWorkflows } from './SlowestWorkflows'
import { useFleetView, type FleetView } from './useFleetView'
import { WhenRunsStart } from './WhenRunsStart'

const RepoDurations = () => {
  const { data, isLoading } = useOverview()
  const loading = useFirstLoad(isLoading, data !== undefined)
  const vars = useVariables()
  const cards = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  return loading || cards.length > 0 ? (
    <SlowAndFragile cards={cards} window={data?.window} loading={loading} />
  ) : null
}

const noneFinished = (
  <NothingInRange
    title="No run passed or failed"
    why="Choose a wider time range, or wait until a run is done."
  />
)

/** Every run of the range by the interval it started in and how it ended. */
export const FleetRuns = ({ fleet }: { fleet: FleetView }) => (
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
      <div className="hm-chart">
        <RunsChart frame={fleet.frame} runs={fleet.runs} />
      </div>
    </Held>
  </Cell>
)

/** The usual duration per interval, with a band up to what the slowest 5% reach. */
export const FleetTiming = ({ fleet: { summary, frame, ...fleet } }: { fleet: FleetView }) => (
  <Cell
    id="home-duration"
    body="chart"
    size="fill"
    stale={fleet.stale}
    title="Run duration"
    meta={
      fleet.first || !summary.finished
        ? undefined
        : `usually ${duration(summary.p50)} · slowest 5%: ${duration(summary.p95)}`
    }
    info="How long the finished runs of each interval took. The line is the usual time: half of the runs took this long or less. The band reaches up to the slowest 5%; with fewer than 20 finished runs that is the slowest one."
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

/** The failure rate, per interval. */
export const FleetFailureRate = ({ fleet: { summary, frame, ...fleet } }: { fleet: FleetView }) => (
  <Cell
    id="home-failure-rate"
    body="chart"
    size="fill"
    stale={fleet.stale}
    title="Failure rate"
    meta={
      fleet.first || !summary.finished
        ? undefined
        : failedOf({ failed: summary.failed, of: summary.finished })
    }
    info="Runs that failed or timed out, out of those that passed or failed, in each interval. Cancelled and skipped runs do not count."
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

/** How long runs usually waited for a runner, per interval. */
export const FleetWait = ({ fleet }: { fleet: FleetView }) => {
  const { summary, frame } = fleet
  return (
    <Cell
      id="home-wait"
      body="chart"
      size="fill"
      stale={fleet.stale}
      title="Waiting time"
      meta={fleet.first || summary.queueP50 === null ? undefined : `usually ${duration(summary.queueP50)}`}
      info="How long the runs of each interval usually waited for a runner: half of them waited this long or less. Runs without a reported wait are left out."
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

/** Says once that the range holds no run, in place of the panels that would each say it. */
export const NoRuns = ({ fleet, title = 'Runs' }: { fleet: FleetView; title?: string }) => (
  <Cell id="home-runs" body="chart" size="fill" title={title}>
    <Held fleet={fleet}>
      <NothingInRange
        title="No runs in this range"
        why="Runs appear here as soon as a workflow starts inside the selected time range."
      />
    </Held>
  </Cell>
)

/** The panels of one tab of the home; each tab fits one screen. A range without a run says so once, in one panel. */
export const FleetPanels = ({ view }: { view: Exclude<HomeView, 'dashboard' | 'extensions'> }) => {
  const fleet = useFleetView()
  const { runs, first, stale, failure } = fleet
  if (view === 'health')
    return (
      <div className="panel-frame hm-frame is-list">
        <HealthByRepo />
        <RepoDurations />
        <SlowestWorkflows fleet={fleet} />
      </div>
    )
  if (!first && (failure || runs.length === 0)) return <NoRuns fleet={fleet} />
  if (view === 'overview')
    return (
      <div className="panel-frame hm-frame">
        <NeedsAttention fleet={fleet} />
        <FleetRuns fleet={fleet} />
      </div>
    )
  if (view === 'trends')
    return (
      <div className="panel-frame hm-frame is-quad">
        <FleetRuns fleet={fleet} />
        <FleetFailureRate fleet={fleet} />
        <FleetTiming fleet={fleet} />
        <FleetWait fleet={fleet} />
      </div>
    )
  return (
    <div className="panel-frame hm-frame is-list">
      <RunsByWorkflow fleet={fleet} />
      <DurationDistribution id="home-duration-bands" size="fill" runs={runs} loading={first} stale={stale} />
      <WhenRunsStart fleet={fleet} />
    </div>
  )
}
