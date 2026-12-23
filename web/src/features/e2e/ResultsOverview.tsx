import { replacePlace } from '../../app/address'
import { flakyBands, href } from '../../app/route'
import { count, plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { Cell, ErrorState, Segmented, Stat, StatGrid } from '../../ui'
import { ROOM_ROWS } from '../fleet/room'
import { ms, share, slowestText } from './derive'
import { useE2EFleet } from './e2eApi'
import { failingText } from './failing'
import type { ResultsRoute } from './openIn'
import { NoRow } from './ResultLists'
import { ChartPanel, chartViews, ErrorsPanel, TestsPanel, useTests, type TopTab } from './ResultPanels'
import { isSwapping, ResultsMenu } from './StatList'
import type { E2EFleet } from './types'

const FEW = 6

const Figures = ({ route, fleet }: { route: ResultsRoute; fleet: E2EFleet | undefined }) => {
  const failing = useTests(route, 'failing').data?.pages[0]
  const flaky = useTests(route, 'flaky').data?.pages[0]
  const bands = flaky?.severity
  const often = bands
    ? flakyBands
        .filter((b) => bands[b] > 0)
        .map((b) => `${bands[b]} ${b}`)
        .join(', ')
    : ''
  const rate = fleet?.pass_rate ?? null
  return (
    <StatGrid>
      <Stat
        id="results-failing"
        title="Failing tests"
        info="Tests that failed at least once in the time range after their retries. Still failing are those that failed in their newest run too, without the quarantined ones."
        {...(failing ? { value: count(failing.total) } : {})}
        tone={failing?.failing && failing.failing.still > 0 ? 'danger' : 'neutral'}
        sub={failing ? failingText(failing) : undefined}
        drill={{ to: href({ ...route, tab: 'failing' }), label: 'List the failing tests' }}
      />
      <Stat
        id="results-flaky"
        title="Flaky tests"
        info="Tests that passed on a retry of the same run, or that one commit both failed and passed. Often is 20% of their runs or more, sometimes 5% or more, rarely less."
        {...(flaky ? { value: count(flaky.total) } : {})}
        tone={bands && bands.often > 0 ? 'warn' : 'neutral'}
        sub={flaky ? often || 'none in this time range' : undefined}
        drill={{ to: href({ ...route, tab: 'flaky' }), label: 'List the flaky tests' }}
      />
      <Stat
        id="results-clean"
        title="Clean runs"
        info="Runs with test results in which no test failed after its retries. A workflow run with several stacks counts once for each."
        {...(fleet ? { value: share(rate) } : {})}
        sub={
          fleet && rate !== null
            ? `${count(Math.round(rate * fleet.run_count))} of ${plural(fleet.run_count, 'run')}`
            : undefined
        }
        drill={{ to: href({ ...route, tab: 'runs' }), label: 'List the runs' }}
      />
      <Stat
        id="results-duration"
        title="Usual duration"
        info="From the first test of a run to its last. Half of the runs took this long or less."
        {...(fleet
          ? {
              value: ms(fleet.p50_ms),
              sub: fleet.p95_ms === null ? 'no report has times' : slowestText(fleet.p95_ms),
            }
          : {})}
        drill={{ to: href({ ...route, tab: 'slowest' }), label: 'List the slowest tests' }}
      />
    </StatGrid>
  )
}

const topViews: { value: TopTab; label: string }[] = [
  { value: 'failing', label: 'Failing' },
  { value: 'flaky', label: 'Flaky' },
  { value: 'slowest', label: 'Slowest' },
]

const TopSwitch = ({ route, value }: { route: ResultsRoute; value: TopTab }) => (
  <Segmented
    label="Tests to list"
    value={value}
    options={topViews}
    onChange={(v) => {
      const { top: _, ...rest } = route
      replacePlace(href(v === 'failing' ? rest : { ...rest, top: v }))
    }}
  />
)

const ChartSwitch = ({ route }: { route: ResultsRoute }) => (
  <Segmented
    label="What to draw over time"
    value={route.chart ?? 'runs'}
    options={chartViews}
    onChange={(v) => {
      const { chart: _, ...rest } = route
      replacePlace(href(v === 'runs' ? rest : { ...rest, chart: v }))
    }}
  />
)

/** How the suites are doing on one screen: how many tests fail and are flaky, how many runs are clean and how long one takes, then which tests they are, which errors come most, and one of five charts over time, each with the way to its list. */
export const ResultsOverview = ({ route }: { route: ResultsRoute }) => {
  const { hourly, query } = useE2EFleet(route.only ?? '', route)
  const room = useRoomForLists(ROOM_ROWS)
  const fleet = query.data?.pages[0]
  const menu = <ResultsMenu repo={route.only ?? ''} />
  const top: TopTab = route.top ?? 'failing'
  const rows = room ? {} : { rows: FEW }
  if (query.isError && !fleet)
    return (
      <Cell id="results-error" size="fill" body="list" title="Test results">
        <ErrorState error={query.error} repo={route.only} onRetry={() => void query.refetch()} />
      </Cell>
    )
  if (fleet && fleet.run_count === 0)
    return (
      <>
        {menu}
        <Cell id="results-none" size="fill" body="list" title="Test results">
          <NoRow route={route} kept={fleet.coverage.stored_history} />
        </Cell>
      </>
    )
  return (
    <>
      {menu}
      <Figures route={route} fleet={fleet} />
      <div className={`panel-frame e2e-overview${room ? '' : ' is-whole'}`}>
        <TestsPanel
          id="results-top"
          route={route}
          tab={top}
          actions={<TopSwitch route={route} value={top} />}
          {...rows}
        />
        <div>
          <ErrorsPanel route={route} {...rows} />
          <ChartPanel
            id="results-over-time"
            title="Over time"
            view={route.chart ?? 'runs'}
            route={route}
            fleet={fleet}
            hourly={hourly}
            busy={isSwapping(query)}
            size={room ? 'fill' : 'm'}
            actions={<ChartSwitch route={route} />}
          />
        </div>
      </div>
    </>
  )
}
