import { useMemo, type ReactNode } from 'react'
import { go } from '../../app/navigate'
import { setTimeRange, useTimeRange } from '../../app/range'
import { flakyBands, href, type FlakyBand } from '../../app/route'
import { RankBars, TimeSeries, type RankRow, type TimeBucket, type TimeSeriesProps } from '../../lib/chart'
import { plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { Cell, Empty, ErrorState, RouteLink, Skeleton } from '../../ui'
import { causeParts } from './causeText'
import { isAside, ms, share, titleOf } from './derive'
import { useE2EFleet, useE2EScope, useE2eSuitesInfiniteQuery, useE2eTestsInfiniteQuery } from './e2eApi'
import { errorTitle } from './ErrorRows'
import { useE2eErrorsInfiniteQuery } from './errorsApi'
import type { ErrorStat } from './errorStats'
import type { ResultsRoute } from './ResultFilters'
import { NoRow, sortOf, suiteHref, testText, type TestTab } from './ResultLists'
import './results.css'
import { grownText, suiteSize } from './size'
import { stackName } from './stacks'
import { isSwapping } from './StatList'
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
import type { E2EFleet, Severity, SuiteStat, TestStat } from './types'

const TOP = 5
const TOP_FLAKY = 4
const MINUTE_MS = 60_000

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

type Drawn = Pick<TimeSeriesProps, 'form' | 'kind' | 'series' | 'band'>

type ChartPanelProps = {
  id: string
  title: string
  info: string
  meta: string | undefined
  busy: boolean
  frame: TrendFrame | undefined
  none?: string | undefined
  draw: (frame: TrendFrame) => Drawn
  onPick: (bucket: TimeBucket) => void
}

const ChartPanel = ({ id, title, info, meta, busy, frame, none, draw, onPick }: ChartPanelProps) => (
  <Cell id={id} size="m" body="chart" title={title} info={info} meta={meta} busy={busy} data={frame?.points}>
    {!frame ? (
      <Skeleton lines={6} />
    ) : none ? (
      <Empty title={none} />
    ) : (
      <TimeSeries label={title} axis={frame.axis} size={frame.size} onPick={onPick} {...draw(frame)} />
    )}
  </Cell>
)

const sizeText = (fleet: E2EFleet | undefined, repo: string): string | undefined => {
  const size = fleet ? suiteSize(fleet.trend) : null
  if (!size) return undefined
  return [plural(size.tests, 'test'), repo ? grownText(size) : ''].filter(Boolean).join(', ')
}

type ChartsProps = { route: ResultsRoute; fleet: E2EFleet | undefined; hourly: boolean; busy: boolean }

/** Runs, tests, duration, failure rate and size over time. */
export const Charts = ({ route, fleet, hourly, busy }: ChartsProps) => {
  const frame = useFrame(fleet, hourly)
  const repo = route.repo ?? ''
  const every = hourly ? 'hour' : 'day'
  const size = sizeText(fleet, repo)
  const shared = { busy, frame, onPick: openRuns(route) }
  return (
    <>
      <ChartPanel
        {...shared}
        id="results-runs"
        title="Runs by result"
        info={`Runs with test results, one column for each ${every}. A workflow run with several stacks counts once for each. Click a column to see its runs.`}
        meta={fleet && `${share(fleet.pass_rate)} of ${fleet.run_count} clean`}
        draw={(f) => ({ form: 'stack', kind: 'count', series: runSeries(f) })}
      />
      <ChartPanel
        {...shared}
        id="results-tests"
        title="Tests by result"
        info={`Every result of every test after its retries, one column for each ${every}. Flaky and not run count the runs whose report can tell. Click a name of the legend to leave it out.`}
        meta={fleet && `${fleet.totals.failed} of ${fleet.totals.tests} failed`}
        draw={(f) => ({ form: 'stack', kind: 'count', series: testSeries(f) })}
      />
      <ChartPanel
        {...shared}
        id="results-time"
        title="Duration of a run"
        info="From the first test of a run to its last: the middle run, and up to p95, which nineteen of twenty runs stay under."
        meta={fleet && fleet.p50_ms !== null ? `${ms(fleet.p50_ms)} median` : undefined}
        none={fleet && fleet.p50_ms === null ? 'No run in this range has its time' : undefined}
        draw={(f) => ({ form: 'line', kind: 'seconds', ...timeSeries(f) })}
      />
      <ChartPanel
        {...shared}
        id="results-rates"
        title="Failing and flaky runs"
        info="The share of runs in which a test failed after its retries, and in which one passed on a retry, among the runs whose report can tell."
        meta={fleet && fleet.pass_rate !== null ? `${share(1 - fleet.pass_rate)} failing` : undefined}
        draw={(f) => ({ form: 'line', kind: 'percent', series: rateSeries(f) })}
      />
      <ChartPanel
        {...shared}
        id="results-size"
        title="Tests in a run"
        info={`The middle run of each ${every}, without the runs that miss a part of their report. ${
          repo
            ? 'The number with a sign is the change since the first day of the time range.'
            : 'The runs of all repositories count together: pick one to see if its suite grows.'
        }`}
        meta={size}
        none={fleet && !size ? 'No run in this range has a whole report' : undefined}
        draw={(f) => ({ form: 'line', kind: 'count', series: sizeSeries(f) })}
      />
    </>
  )
}

type TopProps = {
  id: string
  title: string
  info: string
  to: string
  total: number | undefined
  kind: 'count' | 'seconds'
  rows: RankRow[]
  none: string
  query: { isError: boolean; error?: unknown; refetch: () => unknown }
  busy: boolean
  size?: 'm' | 'grow'
  lead?: ReactNode
}

const TopPanel = ({
  id,
  title,
  info,
  to,
  total,
  kind,
  rows,
  none,
  query,
  busy,
  size = 'grow',
  lead,
}: TopProps) => (
  <Cell
    id={id}
    size={size}
    title={title}
    info={info}
    busy={busy}
    data={rows}
    {...(total ? { seeAll: { to, label: `All ${total}` } } : {})}
  >
    {query.isError && total === undefined ? (
      <ErrorState error={query.error} onRetry={() => void query.refetch()} />
    ) : total === undefined ? (
      <Skeleton lines={TOP * 2} />
    ) : rows.length === 0 ? (
      <Empty size="inline" title={none} />
    ) : (
      <>
        {lead}
        <RankBars label={title} kind={kind} rows={rows} />
      </>
    )}
  </Cell>
)

const ranOf = (t: TestStat): number => t.runs - t.skipped

const signsOf = (t: TestStat): number => (t.flaky ?? 0) + t.mixed_commits

type Bar = { value: (t: TestStat) => number; fact: (t: TestStat) => string; color: string; none: string }

const bars: Record<TestTab, Bar> = {
  tests: {
    value: (t) => t.failed,
    fact: (t) => `${share(t.failure_rate)} of ${plural(ranOf(t), 'run')}`,
    color: 'var(--danger)',
    none: 'No test failed in this time range.',
  },
  flaky: {
    value: signsOf,
    fact: (t) => `${share(signsOf(t) / Math.max(1, ranOf(t)))} of ${plural(ranOf(t), 'run')}`,
    color: 'var(--warn)',
    none: 'No test passed on a retry, and no commit both failed and passed one.',
  },
  slowest: {
    value: (t) => (t.p95_ms ?? 0) / 1000,
    fact: (t) => `${ms(t.p50_ms)} median`,
    color: 'var(--viz-1)',
    none: 'No report has the time of a test.',
  },
}

const testRow =
  ({ value, fact, color }: Bar, fleet: boolean) =>
  (t: TestStat): RankRow => ({
    id: `${t.repo}/${t.framework}/${t.id}`,
    label: titleOf(t),
    value: value(t),
    note: [fact(t), fleet ? nameOf(t.repo) : t.project, isAside(t) ? 'quarantined' : '']
      .filter(Boolean)
      .join(' · '),
    color,
    to: href({ name: 'e2e', repo: t.repo, test: t.id }),
  })

type TopTestsProps = { route: ResultsRoute; tab: TestTab; rows?: number } & Pick<TopProps, 'id' | 'size'> & {
    lead?: (severity: Severity) => ReactNode
  }

/** The tests that fail most, are the slowest or the flakiest. */
export const TopTests = ({ route, tab, rows = TOP, lead, ...panel }: TopTestsProps) => {
  const repo = route.repo ?? ''
  const query = useE2eTestsInfiniteQuery({ ...useE2EScope(repo, route), sort: sortOf[tab] })
  const data = query.data?.pages[0]
  const bar = bars[tab]
  return (
    <TopPanel
      {...panel}
      {...testText[tab]}
      to={href({ ...route, tab })}
      total={data?.total}
      kind={tab === 'slowest' ? 'seconds' : 'count'}
      rows={(data?.tests ?? [])
        .filter((t) => bar.value(t) > 0)
        .slice(0, rows)
        .map(testRow(bar, repo === ''))}
      none={bar.none}
      query={query}
      busy={isSwapping(query)}
      lead={data?.severity ? lead?.(data.severity) : null}
    />
  )
}

const bandText: Record<FlakyBand, { label: string; about: string }> = {
  often: { label: 'Often', about: '20% of runs or more' },
  sometimes: { label: 'Sometimes', about: '5% or more' },
  rarely: { label: 'Rarely', about: 'under 5%' },
}

const FlakyBands = ({ route, severity }: { route: ResultsRoute; severity: Severity }) => (
  <ul className="e2e-bands" aria-label="Flaky tests by how often they are">
    {flakyBands.map((b) => (
      <li key={b} data-band={b} data-empty={severity[b] === 0 || undefined}>
        <RouteLink to={href({ ...route, tab: 'flaky', severity: b })} className="e2e-band row-link">
          <span className="e2e-band-count mono">{severity[b]}</span>
          <span className="e2e-band-name">{bandText[b].label}</span>
          <span className="e2e-band-about muted">{bandText[b].about}</span>
        </RouteLink>
      </li>
    ))}
  </ul>
)

/** The flakiest tests under how many there are of each kind. */
export const TopFlaky = ({ route }: { route: ResultsRoute }) => (
  <TopTests
    id="results-flaky"
    size="m"
    route={route}
    tab="flaky"
    rows={TOP_FLAKY}
    lead={(severity) => <FlakyBands route={route} severity={severity} />}
  />
)

const suiteRow =
  (route: ResultsRoute) =>
  (s: SuiteStat): RankRow => ({
    id: `${s.repo}/${s.framework}`,
    label: route.repo ? stackName(s.framework) : `${nameOf(s.repo)} · ${stackName(s.framework)}`,
    value: s.failed,
    note: [
      `${share(s.failure_rate)} of ${plural(s.runs, 'run')}`,
      s.p50_ms === null ? '' : `${ms(s.p50_ms)} median`,
      s.tests === null ? '' : plural(s.tests, 'test'),
    ]
      .filter(Boolean)
      .join(' · '),
    color: 'var(--danger)',
    to: suiteHref(route)(s),
  })

/** The suites that fail most. */
export const TopSuites = ({ route }: { route: ResultsRoute }) => {
  const query = useE2eSuitesInfiniteQuery(useE2EScope(route.repo ?? '', route))
  const data = query.data?.pages[0]
  return (
    <TopPanel
      id="results-suites"
      title="Suites that fail most"
      info="A suite is what one stack runs in one repository, by how many of its runs had a failed test. Open one for its own trend, tests and errors."
      to={href({ ...route, tab: 'suites' })}
      total={data?.total}
      kind="count"
      rows={(data?.suites ?? []).slice(0, TOP).map(suiteRow(route))}
      none="No suite ran in this time range."
      query={query}
      busy={isSwapping(query)}
    />
  )
}

const errorRow =
  (route: ResultsRoute) =>
  (e: ErrorStat): RankRow => ({
    id: `${e.repo}/${e.id}`,
    label: causeParts(errorTitle(e)).name,
    value: e.count,
    note: [`${plural(e.tests, 'test')}, ${plural(e.runs, 'run')}`, route.repo ? '' : nameOf(e.repo)]
      .filter(Boolean)
      .join(' · '),
    color: 'var(--danger)',
    to: href({ ...route, repo: e.repo, tab: 'errors', error: e.id }),
  })

/** The errors that come most. */
export const TopErrors = ({ route }: { route: ResultsRoute }) => {
  const query = useE2eErrorsInfiniteQuery(useE2EScope(route.repo ?? '', route))
  const data = query.data?.pages[0]
  return (
    <TopPanel
      id="results-errors"
      title="Most common errors"
      info="Failed attempts with the same error, retries included. Long numbers, times and generated names are left out of the comparison."
      to={href({ ...route, tab: 'errors' })}
      total={data?.total}
      kind="count"
      rows={(data?.errors ?? []).slice(0, TOP).map(errorRow(route))}
      none="No test failed in this time range."
      query={query}
      busy={isSwapping(query)}
    />
  )
}

/** How the suites are doing: runs and tests by result, duration, failure rate and size over time and the flaky tests by how often they are, then what fails, which errors come most and what is slow, each with the way to its list. */
export const ResultsOverview = ({ route }: { route: ResultsRoute }) => {
  const { hourly, query } = useE2EFleet(route.repo ?? '', route)
  const fleet = query.data?.pages[0]
  if (query.isError && !fleet)
    return (
      <Cell id="results-error" size="fill" body="list" title="Test results">
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      </Cell>
    )
  if (fleet && fleet.run_count === 0)
    return (
      <Cell id="results-none" size="fill" body="list" title="Test results">
        <NoRow route={route} kept={fleet.coverage.stored_history} />
      </Cell>
    )
  return (
    <>
      <div className="e2e-row is-charts">
        <Charts route={route} fleet={fleet} hourly={hourly} busy={isSwapping(query)} />
        <TopFlaky route={route} />
      </div>
      <div className="e2e-row is-ranks">
        {route.repo && route.framework ? null : <TopSuites route={route} />}
        <TopTests id="results-failing" route={route} tab="tests" />
        <TopErrors route={route} />
        <TopTests id="results-slowest" route={route} tab="slowest" />
      </div>
    </>
  )
}
