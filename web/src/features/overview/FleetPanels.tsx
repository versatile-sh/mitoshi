import { useMemo } from 'react'
import { matchesRepo, useVariables } from '../../app/variables'
import { duration, plural } from '../../lib/format'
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
    title="No finished runs"
    why="Choose a wider time range or wait for a workflow to finish."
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

/** The median duration per interval with its band up to the p95. */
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
export const FleetWait = ({ fleet }: { fleet: FleetView }) => {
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
