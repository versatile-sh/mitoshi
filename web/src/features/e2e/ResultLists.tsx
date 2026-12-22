import { flakyBands, focusIn, href, type FlakyBand, type ResultFilter } from '../../app/route'
import { plural } from '../../lib/format'
import { Button, Empty, Segmented, Toolbar } from '../../ui'
import { BadgeAction } from './BadgeDialog'
import {
  useE2EFleet,
  useE2EScope,
  useE2eSpecsInfiniteQuery,
  useE2eSuitesInfiniteQuery,
  useE2eTestsInfiniteQuery,
  type TestSort,
} from './e2eApi'
import {
  isNarrowed,
  narrow,
  TestSearch,
  unfollowed,
  withoutFilters,
  type ResultsRoute,
} from './ResultFilters'
import { capital, stackOf, unitOf } from './stacks'
import { isSwapping, NoReports, NothingLeft, rankedOver, StatList } from './StatList'
import { RunRows, SpecStatRows, SuiteRows, TestStatRows } from './StatRows'
import type { Coverage, Framework, Severity, SuiteStat } from './types'
import { useSettled } from './useSettled'

export type TestTab = 'tests' | 'flaky' | 'slowest'

export const sortOf: Record<TestTab, TestSort> = { tests: 'failing', flaky: 'flaky', slowest: 'slowest' }

const csvName: Record<TestTab, string> = {
  tests: 'the tests',
  flaky: 'the flaky tests',
  slowest: 'the slowest tests',
}

/** The name of each ranking of tests and what it counts. */
export const testText: Record<TestTab, { title: string; info: string }> = {
  tests: {
    title: 'Tests that fail most',
    info: 'Tests by how many of their runs failed after every retry.',
  },
  flaky: {
    title: 'Flaky tests',
    info: 'Two signs, counted apart: the test passed on a retry of the same run, or separate runs of one commit both failed and passed it. Often is 20% of its runs or more, Sometimes 5% or more.',
  },
  slowest: {
    title: 'Slowest tests',
    info: 'Tests by p95: nineteen of twenty of their runs took less.',
  },
}

/** What holds the tests of these stacks: their own word when all share it, else files. */
export const fileWords = (tools: readonly Framework[]): { unit: string; units: string } =>
  new Set(tools.map((t) => stackOf(t).units)).size === 1 ? unitOf(tools) : { unit: 'file', units: 'files' }

const coverageOf = (c: Coverage): string =>
  [
    plural(c.runs, 'run'),
    c.runs_missing_shards > 0 ? `${c.runs_missing_shards} with a missing shard` : '',
    c.runs_limited > 0 ? `${c.runs_limited} with a limited report` : '',
    c.truncated ? 'older runs left out' : '',
  ]
    .filter(Boolean)
    .join(', ')

/** How many rows a ranking has and over how many runs; sample data adds which filter it cannot follow. */
export const rankedIn = (
  route: ResultsRoute,
  rows: string,
  c: Coverage,
  followed: readonly (keyof ResultFilter)[] = ['framework', 'project'],
): string => {
  const not = unfollowed(route, followed)
  return `${rankedOver(rows, c)}${not ? `, sample data not narrowed by ${not}` : ''}`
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
  const repo = route.repo ?? ''
  const { scope, query } = useE2EFleet(repo, route)
  const data = query.data?.pages[0]
  const runs = query.data?.pages.flatMap((p) => p.runs) ?? []
  return (
    <StatList
      title="Runs with tests"
      info="The workflow runs that left test results, newest first, with one row for each stack. Open one to see what broke in it."
      csv={{ path: 'e2e', params: scope, name: 'the runs' }}
      actions={repo ? <BadgeAction repo={repo} /> : undefined}
      meta={data ? coverageOf(data.coverage) : undefined}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={runs.length}
      empty={<NoRow route={route} kept={data?.coverage.stored_history ?? true} />}
    >
      <RunRows runs={runs} fleet={!repo} />
    </StatList>
  )
}

/** The results of one suite, with the filters of the page. */
export const suiteHref =
  (route: ResultsRoute) =>
  ({ repo, framework }: Pick<SuiteStat, 'repo' | 'framework'>): string =>
    href({ name: 'e2e', repo, ...focusIn('overview', repo, { ...route, framework }) })

/** The suites, one for each stack of each repository, most failing runs first. */
export const SuitesList = ({ route }: { route: ResultsRoute }) => {
  const repo = route.repo ?? ''
  const scope = useE2EScope(repo, route)
  const query = useE2eSuitesInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const suites = query.data?.pages.flatMap((p) => p.suites) ?? []
  return (
    <StatList
      title="Suites that fail most"
      info="A suite is what one stack runs in one repository. They are ordered by how many of their runs had a failed test; open one for its trend, its tests and its errors."
      csv={{ path: 'e2e/suites', params: scope, name: 'the suites' }}
      meta={data ? rankedOver(plural(data.total, 'suite'), data.coverage) : undefined}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={suites.length}
      empty={<NoRow route={route} kept={data?.coverage.stored_history ?? true} />}
    >
      <SuiteRows suites={suites} fleet={!repo} to={suiteHref(route)} />
    </StatList>
  )
}

/** The files of the suites, or what their stack calls them, slowest first. */
export const FilesList = ({ route, tools }: { route: ResultsRoute; tools: readonly Framework[] }) => {
  const repo = route.repo ?? ''
  const scope = useE2EScope(repo, route)
  const query = useE2eSpecsInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const specs = query.data?.pages.flatMap((p) => p.specs) ?? []
  const { unit, units } = fileWords(route.framework ? [route.framework] : tools)
  return (
    <StatList
      title={`Slowest ${units}`}
      info={`${capital(units)} by p95: nineteen of twenty of their runs took less. Open one to see its tests.`}
      csv={{ path: 'e2e/specs', params: scope, name: `the ${units}` }}
      meta={data ? rankedIn(route, plural(data.total, unit, units), data.coverage) : undefined}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={specs.length}
      empty={<NoRow route={route} kept={data?.coverage.stored_history ?? true} />}
    >
      <SpecStatRows specs={specs} fleet={!repo} unit={unit} />
    </StatList>
  )
}

const bandLabel: Record<FlakyBand, string> = { often: 'Often', sometimes: 'Sometimes', rarely: 'Rarely' }

const Bands = ({ route, severity }: { route: ResultsRoute; severity: Severity }) => {
  const all = flakyBands.reduce((sum, b) => sum + severity[b], 0)
  return (
    <Segmented<FlakyBand | 'all'>
      label="How often"
      value={route.severity ?? 'all'}
      options={[
        { value: 'all', label: `All ${all}` },
        ...flakyBands.map((b) => ({ value: b, label: `${bandLabel[b]} ${severity[b]}` })),
      ]}
      onChange={(band) => {
        const { severity: _, ...rest } = route
        narrow(band === 'all' ? rest : { ...rest, severity: band })
      }}
    />
  )
}

/** The tests over the time range in the order of the open view, narrowed to a file, a text or a band as well. */
export const TestsList = ({ route, tab }: { route: ResultsRoute; tab: TestTab }) => {
  const repo = route.repo ?? ''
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
  return (
    <StatList
      {...testText[tab]}
      csv={{ path: 'e2e/tests', params: arg, name: csvName[tab] }}
      meta={data ? rankedIn(route, plural(data.total, 'test'), data.coverage) : undefined}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={rows.length}
      empty={
        tab === 'flaky' && data?.coverage.runs && !route.q && !spec ? (
          <Empty title={band ? 'No flaky test of this kind' : 'No flaky test in this time range'}>
            No test passed on a retry, and no commit both failed and passed one
            {band || isNarrowed(route) ? ', as far as the filters go' : ''}.
          </Empty>
        ) : (
          <NoRow route={route} kept={data?.coverage.stored_history ?? true} />
        )
      }
      actions={
        <Toolbar>
          <TestSearch route={route} />
          {tab === 'flaky' && data?.severity ? <Bands route={route} severity={data.severity} /> : null}
          {spec ? (
            <Button
              variant="secondary"
              icon="x"
              onClick={() => {
                const { spec: _, ...rest } = route
                narrow(rest)
              }}
            >
              {spec}
            </Button>
          ) : null}
        </Toolbar>
      }
    >
      <TestStatRows tests={rows} tab={tab} fleet={!repo} />
    </StatList>
  )
}
