import { useMemo, type ReactNode } from 'react'
import { go } from '../../app/navigate'
import { setTimeRange, useTimeRange } from '../../app/range'
import { href, type OtherChart } from '../../app/route'
import { TimeSeries, type TimeBucket, type TimeSeriesProps } from '../../lib/chart'
import { count, plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Cell, Empty, ErrorState, Skeleton } from '../../ui'
import { useE2EScope, useE2eSuitesInfiniteQuery, useE2eTestsInfiniteQuery } from './e2eApi'
import { ErrorRows } from './ErrorRows'
import { useE2eErrorsInfiniteQuery } from './errorsApi'
import { openHref, type ResultsRoute } from './openIn'
import { NoTest, sortOf, suiteHref, testText, type TestTab } from './ResultLists'
import './results.css'
import { grownText, suiteSize } from './size'
import { isSwapping } from './StatList'
import { SuiteRows, TestStatRows } from './StatRows'
import {
  axisOf,
  DAY_MS,
  frameOf,
  HOUR_MS,
  rateSeries,
  runSeries,
  sizeSeries,
  testSeries,
  timeSeries,
  type TrendFrame,
} from './trend'
import type { E2EFleet } from './types'

const MINUTE_MS = 60_000
const MANY = 30

type ListPanelProps = { route: ResultsRoute; rows?: number }

type Asked = { isError: boolean; error?: unknown; refetch: () => unknown }

const Unread = ({ query, lines }: { query: Asked; lines: number }) =>
  query.isError ? (
    <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  ) : (
    <Skeleton lines={lines} />
  )

const allOf = (route: ResultsRoute, total: number | undefined) =>
  total ? { seeAll: { to: href(route), label: `All ${count(total)}` } } : {}

/** One order of the tests of a time range, its first page. */
export const useTests = (route: ResultsRoute, tab: TestTab) =>
  useE2eTestsInfiniteQuery({ ...useE2EScope(route.only ?? '', route), sort: sortOf[tab] })

/** A ranking of tests that a panel shows. */
export type TopTab = Exclude<TestTab, 'tests'>

/** The list of a panel that shows one alone, by the id of the panel. */
export const testsOf: Readonly<Record<string, TopTab>> = {
  'results-failing': 'failing',
  'results-flaky': 'flaky',
  'results-slowest': 'slowest',
}

type TestsPanelProps = ListPanelProps & { id: string; tab: TopTab; actions?: ReactNode }

/** The tests that fail most, are flaky or take longest, each opening in its list. */
export const TestsPanel = ({ id, route, tab, rows = MANY, actions }: TestsPanelProps) => {
  const query = useTests(route, tab)
  const data = query.data?.pages[0]
  return (
    <Cell
      id={id}
      size="fill"
      body="list"
      scroll
      title="Tests"
      info={`${testText[tab].title}. ${testText[tab].info}`}
      busy={isSwapping(query)}
      actions={actions}
      {...allOf({ ...route, tab }, data?.total)}
    >
      {!data ? (
        <Unread query={query} lines={12} />
      ) : data.tests.length === 0 ? (
        <NoTest tab={tab} />
      ) : (
        <TestStatRows
          tests={data.tests.slice(0, rows)}
          tab={tab}
          fleet={!route.only}
          to={(t) => openHref({ ...route, tab }, t)}
        />
      )}
    </Cell>
  )
}

/** The errors that come most, each opening in its list. */
export const ErrorsPanel = ({ route, rows = MANY }: ListPanelProps) => {
  const query = useE2eErrorsInfiniteQuery(useE2EScope(route.only ?? '', route))
  const data = query.data?.pages[0]
  const to: ResultsRoute = { ...route, tab: 'errors' }
  return (
    <Cell
      id="results-errors"
      size="fill"
      body="list"
      scroll
      title="Most common errors"
      info="Failed attempts with the same error, retries included. Long numbers, times and generated names are left out of the comparison."
      busy={isSwapping(query)}
      {...allOf(to, data?.total)}
    >
      {!data ? (
        <Unread query={query} lines={6} />
      ) : data.errors.length === 0 ? (
        <Empty title="No error in this time range" />
      ) : (
        <ErrorRows errors={data.errors.slice(0, rows)} fleet={!route.only} to={(e) => openHref(to, e)} />
      )}
    </Cell>
  )
}

/** The suites that fail most, each opening its own results. */
export const SuitesPanel = ({ route, rows = MANY }: ListPanelProps) => {
  const query = useE2eSuitesInfiniteQuery(useE2EScope(route.only ?? '', route))
  const data = query.data?.pages[0]
  return (
    <Cell
      id="results-suites"
      size="fill"
      body="list"
      scroll
      title="Suites that fail most"
      info="A suite is what one stack runs in one repository, by how many of its runs had a failed test."
      busy={isSwapping(query)}
      {...allOf({ ...route, tab: 'suites' }, data?.total)}
    >
      {!data ? (
        <Unread query={query} lines={6} />
      ) : data.suites.length === 0 ? (
        <Empty title="No suite ran in this time range" />
      ) : (
        <SuiteRows suites={data.suites.slice(0, rows)} fleet={!route.only} to={suiteHref(route)} />
      )}
    </Cell>
  )
}

const openRuns =
  (route: ResultsRoute) =>
  ({ start, end }: TimeBucket): void => {
    setTimeRange({ kind: 'custom', from: new Date(start).toISOString(), to: new Date(end).toISOString() })
    go(href({ ...route, tab: 'runs' }))
  }

const useFrame = (fleet: E2EFleet | undefined, hourly: boolean): TrendFrame | undefined => {
  const range = axisOf(useTimeRange(), useNow(MINUTE_MS))
  const size = hourly ? HOUR_MS : DAY_MS
  const from = Math.floor(range.from / size) * size
  const to = Math.ceil(range.to / size) * size
  const days = fleet?.trend
  return useMemo(() => (days && frameOf(days, size, { from, to })) ?? undefined, [days, size, from, to])
}

/** What a chart of the results draws over time. */
export type ChartView = 'runs' | OtherChart

type Drawn = Pick<TimeSeriesProps, 'form' | 'kind' | 'series' | 'band'>

type Drawing = {
  option: string
  title: string
  info: (every: string) => string
  meta?: (fleet: E2EFleet, repo: string) => string | undefined
  draw: (frame: TrendFrame) => Drawn
  none?: string
}

const sizeText = (fleet: E2EFleet, repo: string): string | undefined => {
  const size = suiteSize(fleet.trend)
  return size
    ? [plural(size.tests, 'test'), repo ? grownText(size) : ''].filter(Boolean).join(', ')
    : undefined
}

const drawings: Record<ChartView, Drawing> = {
  runs: {
    option: 'Runs',
    title: 'Runs by result',
    info: (every) =>
      `Runs with test results, one column for each ${every}. A workflow run with several stacks counts once for each. Click a column to see its runs.`,
    draw: (f) => ({ form: 'stack', kind: 'count', series: runSeries(f) }),
  },
  tests: {
    option: 'Tests',
    title: 'Tests by result',
    info: (every) =>
      `Every result of every test after its retries, one column for each ${every}. Flaky and not run count the runs whose report can tell. Click a name of the legend to leave it out.`,
    meta: ({ totals }) => `${count(totals.failed)} of ${count(totals.tests)} failed`,
    draw: (f) => ({ form: 'stack', kind: 'count', series: testSeries(f) }),
  },
  time: {
    option: 'Duration',
    title: 'Duration of a run',
    info: () =>
      'From the first test of a run to its last. The line is the usual time: half of the runs took this long or less. The band reaches up to the slowest 5%.',
    draw: (f) => ({ form: 'line', kind: 'seconds', ...timeSeries(f) }),
    none: 'No run in this range has its time',
  },
  rates: {
    option: 'Rates',
    title: 'Failing and flaky runs',
    info: () =>
      'The share of runs in which a test failed after its retries, and in which one passed on a retry, among the runs whose report can tell.',
    draw: (f) => ({ form: 'line', kind: 'percent', series: rateSeries(f) }),
  },
  size: {
    option: 'Size',
    title: 'Tests in a run',
    info: (every) =>
      `How many tests a run of each ${every} usually has, without the runs that miss a part of their report. The runs of all repositories count together. Pick one to see by how many tests it grew since the first day.`,
    meta: sizeText,
    draw: (f) => ({ form: 'line', kind: 'count', series: sizeSeries(f) }),
    none: 'No run in this range has a whole report',
  },
}

/** The charts as the options of a switch. */
export const chartViews = (['runs', 'tests', 'time', 'rates', 'size'] as const).map((value) => ({
  value,
  label: drawings[value].option,
}))

/** The chart of a panel that shows one alone, by the id of the panel. */
export const chartOf: Readonly<Record<string, ChartView>> = {
  'results-runs': 'runs',
  'results-tests': 'tests',
  'results-time': 'time',
  'results-rates': 'rates',
  'results-size': 'size',
}

const isBlank = ({ series }: Drawn): boolean => series.every((s) => s.values.every((v) => v === null))

type ChartPanelProps = {
  id: string
  view: ChartView
  route: ResultsRoute
  fleet: E2EFleet | undefined
  hourly: boolean
  busy: boolean
  /** The name of a panel whose reader changes the chart; one that shows one chart alone has the name of the chart. */
  title?: string
  size?: 'fill' | 'm'
  actions?: ReactNode
}

/** One chart of the results over time; a column or a point opens the runs of its time. */
export const ChartPanel = ({
  id,
  view,
  route,
  fleet,
  hourly,
  busy,
  title,
  size = 'm',
  actions,
}: ChartPanelProps) => {
  const frame = useFrame(fleet, hourly)
  const { title: name, info, meta, draw, none } = drawings[view]
  const about = info(hourly ? 'hour' : 'day')
  const drawn = frame && draw(frame)
  return (
    <Cell
      id={id}
      size={size}
      title={title ?? name}
      info={title ? `${name}. ${about}` : about}
      meta={fleet && meta?.(fleet, route.only ?? '')}
      busy={busy}
      data={frame?.points}
      actions={actions}
    >
      {!frame || !drawn ? (
        <Skeleton lines={5} />
      ) : none && isBlank(drawn) ? (
        <Empty title={none} />
      ) : (
        <TimeSeries label={name} axis={frame.axis} size={frame.size} onPick={openRuns(route)} {...drawn} />
      )}
    </Cell>
  )
}
