import { go } from '../../app/navigate'
import { focusIn, href, type ResultFilter } from '../../app/route'
import { count, plural } from '../../lib/format'
import { useSettled } from '../../lib/settled'
import { Empty } from '../../ui'
import { useBeside } from './Beside'
import { titleOf } from './derive'
import {
  useE2EFleet,
  useE2EScope,
  useE2eSpecsInfiniteQuery,
  useE2eSuitesInfiniteQuery,
  useE2eTestsInfiniteQuery,
  type TestSort,
} from './e2eApi'
import { listedKey, openHref, useOpened, type ResultsRoute } from './openIn'
import { isNarrowed, narrow, unfollowed, withoutFilters } from './ResultFilters'
import { capital, stackOf, unitOf } from './stacks'
import { isSwapping, NoReports, NothingLeft, rankedOver, StatList } from './StatList'
import { RunRows, SpecStatRows, SuiteRows, TestStatRows } from './StatRows'
import { HistoryPane } from './TestHistory'
import type { Coverage, Framework, SuiteStat } from './types'

export type TestTab = 'tests' | 'failing' | 'flaky' | 'slowest'

export const sortOf: Record<TestTab, TestSort> = {
  tests: 'all',
  failing: 'failing',
  flaky: 'flaky',
  slowest: 'slowest',
}

/** The lists of tests in the order of their switch: every test, then the failing, the flaky and the slowest ones. */
export const testViews: { value: TestTab; label: string }[] = [
  { value: 'tests', label: 'All' },
  { value: 'failing', label: 'Failing' },
  { value: 'flaky', label: 'Flaky' },
  { value: 'slowest', label: 'Slowest' },
]

const csvName: Record<TestTab, string> = {
  tests: 'the tests',
  failing: 'the failing tests',
  flaky: 'the flaky tests',
  slowest: 'the slowest tests',
}

/** The name of each ranking of tests and what it counts. */
export const testText: Record<TestTab, { title: string; info: string }> = {
  tests: {
    title: 'Every test',
    info: 'The tests by how many of their runs failed after every retry, the ones that never failed at the end.',
  },
  failing: {
    title: 'Failing tests',
    info: 'Those that failed at least once in the time range, by how many of their runs failed after every retry. Quarantined ones come last.',
  },
  flaky: {
    title: 'Flaky tests',
    info: 'Two signs, counted apart: the test passed on a retry of the same run, or separate runs of one commit both failed and passed it. Often is 20% of its runs or more, Sometimes 5% or more.',
  },
  slowest: {
    title: 'Slowest tests',
    info: 'By the time that the slowest 5% of their runs reach. A test without a time is not in the list.',
  },
}

/** What holds the tests of these stacks: their own word when all share it, else files. */
export const fileWords = (tools: readonly Framework[]): { unit: string; units: string } =>
  new Set(tools.map((t) => stackOf(t).units)).size === 1 ? unitOf(tools) : { unit: 'file', units: 'files' }

const coverageOf = (c: Coverage) => ({
  count: plural(c.runs, 'run'),
  more: [
    c.runs_missing_shards > 0 ? `${count(c.runs_missing_shards)} with a missing shard` : '',
    c.runs_limited > 0 ? `${count(c.runs_limited)} with a limited report` : '',
    c.truncated ? 'older runs left out' : '',
  ].filter(Boolean),
})

/** How many rows a ranking has and over how many runs; sample data adds which filter it cannot follow. */
export const rankedIn = (
  route: ResultsRoute,
  rows: string,
  c: Coverage,
  followed: readonly (keyof ResultFilter)[] = ['framework', 'project'],
): ReturnType<typeof rankedOver> => {
  const not = unfollowed(route, followed)
  const { count: ranked, more } = rankedOver(rows, c)
  return { count: ranked, more: not ? [...more, `sample data not narrowed by ${not}`] : more }
}

/** Why a list has no row: the filters leave none, or no run of the time range left a result. */
export const NoRow = ({ route, kept }: { route: ResultsRoute; kept: boolean }) =>
  isNarrowed(route) ? (
    <NothingLeft onClear={() => narrow(withoutFilters(route))} />
  ) : (
    <NoReports kept={kept} />
  )

/** The runs with test results, newest first. */
export const RunsList = ({ route }: { route: ResultsRoute }) => {
  const repo = route.only ?? ''
  const { scope, query } = useE2EFleet(repo, route)
  const data = query.data?.pages[0]
  const runs = query.data?.pages.flatMap((p) => p.runs) ?? []
  return (
    <StatList
      label="Runs with tests"
      view="runs"
      repo={repo}
      csv={{ path: 'e2e', params: scope, name: 'the runs' }}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={runs.length}
      empty={<NoRow route={route} kept={data?.coverage.stored_history ?? true} />}
    >
      <RunRows
        runs={runs}
        fleet={!repo}
        note={{
          ...(data && coverageOf(data.coverage)),
          about:
            'The workflow runs that left test results, newest first, with one row for each stack. Open one to see what broke in it.',
        }}
      />
    </StatList>
  )
}

/** The results of one suite, with the filters of the page. */
export const suiteHref =
  (route: ResultsRoute) =>
  ({ repo, framework }: Pick<SuiteStat, 'repo' | 'framework'>): string =>
    href({ name: 'e2e', only: repo, ...focusIn('overview', { ...route, framework }) })

/** The suites, one for each stack of each repository, most failing runs first. */
export const SuitesList = ({ route }: { route: ResultsRoute }) => {
  const repo = route.only ?? ''
  const scope = useE2EScope(repo, route)
  const query = useE2eSuitesInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const suites = query.data?.pages.flatMap((p) => p.suites) ?? []
  return (
    <StatList
      label="Suites that fail most"
      view="suites"
      repo={repo}
      csv={{ path: 'e2e/suites', params: scope, name: 'the suites' }}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={suites.length}
      empty={<NoRow route={route} kept={data?.coverage.stored_history ?? true} />}
    >
      <SuiteRows
        suites={suites}
        fleet={!repo}
        to={suiteHref(route)}
        note={{
          ...(data && rankedOver(count(data.total), data.coverage)),
          about:
            'A suite is what one stack runs in one repository. They are ordered by how many of their runs had a failed test; open one for its trend, its tests and its errors.',
        }}
      />
    </StatList>
  )
}

/** The files of the suites, or what their stack calls them, slowest first. */
export const FilesList = ({ route, tools }: { route: ResultsRoute; tools: readonly Framework[] }) => {
  const repo = route.only ?? ''
  const scope = useE2EScope(repo, route)
  const query = useE2eSpecsInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const specs = query.data?.pages.flatMap((p) => p.specs) ?? []
  const { unit, units } = fileWords(route.framework ? [route.framework] : tools)
  return (
    <StatList
      label={`Slowest ${units}`}
      view="specs"
      repo={repo}
      csv={{ path: 'e2e/specs', params: scope, name: `the ${units}` }}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={specs.length}
      empty={<NoRow route={route} kept={data?.coverage.stored_history ?? true} />}
    >
      <SpecStatRows
        specs={specs}
        fleet={!repo}
        unit={unit}
        note={{
          ...(data && rankedIn(route, count(data.total), data.coverage)),
          about: `${capital(units)} by the time that the slowest 5% of their runs reach. Open one to see its tests.`,
        }}
      />
    </StatList>
  )
}

const noTest: Record<Exclude<TestTab, 'tests'>, { title: string; why: string }> = {
  failing: { title: 'No test failed in this time range', why: 'Every test that ran passed in the end' },
  flaky: {
    title: 'No flaky test in this time range',
    why: 'No test passed on a retry, and no commit both failed and passed one',
  },
  slowest: { title: 'No test has a time', why: 'The reports of these runs do not say how long a test took' },
}

type NoTestProps = { tab: Exclude<TestTab, 'tests'>; band?: boolean; narrowed?: boolean }

/** Why a ranking of tests is empty although runs left results: no test has what orders it. */
export const NoTest = ({ tab, band = false, narrowed = false }: NoTestProps) => (
  <Empty title={band ? 'No flaky test of this kind' : noTest[tab].title}>
    {noTest[tab].why}
    {band || narrowed ? ', as far as the filters go' : ''}.
  </Empty>
)

/** The tests over the time range in the order of the open view, narrowed to a file, a text or a band as well, with the history of the open one beside them. */
export const TestsList = ({ route, tab }: { route: ResultsRoute; tab: TestTab }) => {
  const repo = route.only ?? ''
  const { spec } = route
  const q = useSettled(route.q ?? '')
  const band = tab === 'flaky' ? route.severity : undefined
  const arg = {
    ...useE2EScope(repo, route),
    sort: sortOf[tab],
    ...(spec ? { spec } : {}),
    ...(q ? { q } : {}),
    ...(band ? { severity: band } : {}),
  }
  const query = useE2eTestsInfiniteQuery(arg)
  const data = query.data?.pages[0]
  const rows = query.data?.pages.flatMap((p) => p.tests) ?? []
  const beside = useBeside()
  const { row, asked } = useOpened(route, rows)
  const open = row && (beside || asked) ? listedKey(row) : ''
  const known = rows.find((t) => listedKey(t) === open)
  const close = () => go(openHref(route, null))
  const { title, info } = testText[tab]
  return (
    <StatList
      label={title}
      view={tab}
      repo={repo}
      csv={{ path: 'e2e/tests', params: arg, name: csvName[tab] }}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={rows.length}
      empty={
        tab !== 'tests' && data?.coverage.runs && !route.q && !spec ? (
          <NoTest tab={tab} band={band !== undefined} narrowed={isNarrowed(route)} />
        ) : (
          <NoRow route={route} kept={data?.coverage.stored_history ?? true} />
        )
      }
      pane={{
        row: open,
        label: known ? `Test ${titleOf(known)}` : 'The open test',
        asked,
        beside,
        onClose: close,
        body:
          row && open ? (
            <HistoryPane
              repo={row.repo}
              test={row.id}
              known={known}
              fleet={!repo}
              to={(t) => openHref(route, t)}
              onClose={beside ? undefined : close}
            />
          ) : null,
      }}
    >
      <TestStatRows
        tests={rows}
        tab={tab}
        fleet={!repo}
        to={(t) => openHref(route, t)}
        open={open}
        note={{
          ...(data && rankedIn(route, count(data.total), data.coverage)),
          about: `${title}. ${info}`,
        }}
      />
    </StatList>
  )
}
