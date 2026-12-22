import { useMemo, type ReactNode } from 'react'
import { go } from '../../app/navigate'
import { e2eTabs, href, type E2ETab, type Route } from '../../app/route'
import { plural } from '../../lib/format'
import {
  Button,
  Cell,
  Empty,
  ErrorState,
  Page,
  Picker,
  Skeleton,
  Stat,
  StatGrid,
  Tabs,
  tabIds,
  type PickerOption,
} from '../../ui'
import '../bounded.css'
import { GuidedEmpty, NoFollowedRepos, useWidenAction } from '../onboarding/empty'
import { KEEP_HISTORY_COMMAND } from '../onboarding/snippets'
import { useOverview } from '../overview/api'
import { ms, share } from './derive'
import {
  PAGE_ROWS,
  useE2EScope,
  useE2eFleetInfiniteQuery,
  useE2eSpecsInfiniteQuery,
  useE2eTestsInfiniteQuery,
  type TestSort,
} from './e2eApi'
import './e2e.css'
import { setUpReports } from './parts'
import { grownText, suiteSize } from './size'
import { RunRows, SpecStatRows, TestStatRows } from './StatRows'
import { TestHistory } from './TestHistory'
import type { Coverage, E2EFleet, TrendDay } from './types'

const ALL = ''
const BASE = 'e2e'

export const e2eTabLabel: Record<E2ETab, string> = {
  runs: 'Runs',
  specs: 'Specs',
  tests: 'Tests',
  flaky: 'Flaky',
  slowest: 'Slowest',
}

const sortOf: Record<'tests' | 'flaky' | 'slowest', TestSort> = {
  tests: 'failing',
  flaky: 'flaky',
  slowest: 'slowest',
}

const listText: Record<E2ETab, { title: string; info: string }> = {
  runs: {
    title: 'Runs with browser tests',
    info: 'The workflow runs that uploaded a browser test report, newest first, with one row for each tool. Open one to see what broke in it.',
  },
  specs: {
    title: 'Slowest spec files',
    info: 'Spec files by their median time over the runs of the time range.',
  },
  tests: {
    title: 'Tests that fail most',
    info: 'Tests by the share of their runs that failed after every retry.',
  },
  flaky: {
    title: 'Flaky tests',
    info: 'Two signs, counted apart: the test passed on a retry of the same run, or separate runs of one commit both failed and passed it.',
  },
  slowest: { title: 'Slowest tests', info: 'Tests by their median time over the runs of the time range.' },
}

const coverageOf = (c: Coverage): string =>
  [
    plural(c.runs, 'run'),
    c.runs_missing_shards > 0 ? `${c.runs_missing_shards} with a missing shard` : '',
    c.runs_limited > 0 ? `${c.runs_limited} with a limited report` : '',
    c.truncated ? `the newest ${c.runs_per_repo} per repository` : '',
  ]
    .filter(Boolean)
    .join(', ')

const last = (values: (number | null)[]): number | undefined => {
  const at = values.findLastIndex((v) => v !== null)
  return at === -1 ? undefined : at
}

const spark = (values: (number | null)[], label: string, kind: 'line' | 'bars' = 'line') => {
  const mark = last(values)
  return { values, label, kind, ...(mark === undefined || kind === 'bars' ? {} : { mark }) }
}

const none = 'Not available: no run in this range could tell.'

const sizeInfo =
  'How many tests and spec files a run has: the middle run of the newest day, without the runs that miss a part of their report.'

const Size = ({ repo, days, loaded }: { repo: string; days: readonly TrendDay[]; loaded: boolean }) => {
  const size = suiteSize(days)
  const grown = repo && size ? grownText(size) : undefined
  return (
    <Stat
      id="e2e-size"
      title="Tests in a run"
      info={`${sizeInfo} ${repo ? 'The number with a sign is the change since the first day of the time range.' : 'The runs of all repositories count together: pick one to see if its suite grows.'}`}
      {...(loaded && !size
        ? { off: 'Not available: no run in this range has a whole report.' }
        : {
            value: size ? String(size.tests) : '–',
            sub: size ? plural(size.specs, 'spec file') : '–',
            spark: spark(
              days.map((d) => d.tests),
              'Tests in a run by day',
            ),
            ...(grown ? { delta: { text: grown, tone: 'neutral' as const } } : {}),
          })}
    />
  )
}

const Overall = ({ repo }: { repo: string }) => {
  const data: E2EFleet | undefined = useE2eFleetInfiniteQuery(useE2EScope(repo)).data?.pages[0]
  const days = data?.trend ?? []
  return (
    <div className="e2e-tiles e2e-trend">
      <StatGrid compact>
        <Stat
          id="e2e-pass-rate"
          title="Clean runs"
          info="The share of runs where no test failed after its retries, by day in the line."
          {...(data && data.pass_rate === null
            ? { off: none }
            : {
                value: data ? share(data.pass_rate) : '–',
                spark: spark(
                  days.map((d) => d.pass_rate),
                  'Clean runs by day',
                ),
              })}
        />
        <Stat
          id="e2e-flaky-rate"
          title="Flaky runs"
          info="The share of runs where a test passed on a retry, among the runs whose report can tell."
          {...(data && data.flaky_rate === null
            ? { off: none }
            : {
                value: data ? share(data.flaky_rate) : '–',
                spark: spark(
                  days.map((d) => d.flaky_rate),
                  'Flaky runs by day',
                ),
              })}
        />
        <Stat
          id="e2e-median"
          title="Median duration"
          info="The middle time of a run, from its first test to its last."
          {...(data && data.p50_ms === null
            ? { off: none }
            : {
                value: data ? ms(data.p50_ms) : '–',
                spark: spark(
                  days.map((d) => d.p50_ms),
                  'Median duration by day',
                ),
              })}
        />
        <Size repo={repo} days={days} loaded={data !== undefined} />
        <Stat
          id="e2e-runs"
          title="Runs"
          info="Runs with a browser test report in the time range, one column a day. A workflow run with both tools counts once for each."
          value={data ? String(data.run_count) : '–'}
          spark={spark(
            days.map((d) => d.runs),
            'Runs by day',
            'bars',
          )}
        />
      </StatGrid>
    </div>
  )
}

type ListQuery = {
  isError: boolean
  error?: unknown
  refetch: () => unknown
  hasNextPage: boolean
  isFetchingNextPage: boolean
  fetchNextPage: () => unknown
}

const List = ({
  tab,
  meta,
  query,
  loaded,
  rows,
  empty,
  actions,
  children,
}: {
  tab: E2ETab
  meta: string | undefined
  query: ListQuery
  loaded: boolean
  rows: number
  empty: ReactNode
  actions?: ReactNode
  children: ReactNode
}) => (
  <Cell
    id="e2e-list"
    size="fill"
    body="list"
    scroll
    title={listText[tab].title}
    info={listText[tab].info}
    meta={meta}
    actions={actions}
    stale={query.isError && loaded}
  >
    {query.isError && !loaded ? (
      <ErrorState error={query.error} onRetry={() => void query.refetch()} />
    ) : !loaded ? (
      <Skeleton lines={8} />
    ) : rows === 0 ? (
      empty
    ) : (
      <>
        {children}
        {query.hasNextPage ? (
          <p className="e2e-more">
            <Button
              variant="ghost"
              disabled={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
            >
              Show {PAGE_ROWS} more
            </Button>
          </p>
        ) : null}
      </>
    )}
  </Cell>
)

const NoReports = ({ kept }: { kept: boolean }) => {
  const widen = useWidenAction()
  return kept ? (
    <GuidedEmpty
      title="No browser test run in this time range"
      why="Upload a Playwright blob report or Cypress results as an artifact of a workflow run and it is listed here."
      action={widen ?? setUpReports}
    />
  ) : (
    <GuidedEmpty
      title="This server keeps no test history"
      why="The runs, specs and tests over time are read from the store. Start Mitoshi with one, and each new run is added."
      action={{ kind: 'command', code: KEEP_HISTORY_COMMAND, label: 'keep history command' }}
    />
  )
}

const RunsList = ({ repo }: { repo: string }) => {
  const query = useE2eFleetInfiniteQuery(useE2EScope(repo))
  const data = query.data?.pages[0]
  const runs = query.data?.pages.flatMap((p) => p.runs) ?? []
  return (
    <List
      tab="runs"
      meta={data ? coverageOf(data.coverage) : undefined}
      query={query}
      loaded={data !== undefined}
      rows={runs.length}
      empty={<NoReports kept={data?.coverage.stored_history ?? true} />}
    >
      <RunRows runs={runs} fleet={!repo} />
    </List>
  )
}

const SpecsList = ({ repo }: { repo: string }) => {
  const query = useE2eSpecsInfiniteQuery(useE2EScope(repo))
  const data = query.data?.pages[0]
  const specs = query.data?.pages.flatMap((p) => p.specs) ?? []
  return (
    <List
      tab="specs"
      meta={data ? `${plural(data.total, 'spec')} in ${plural(data.coverage.runs, 'run')}` : undefined}
      query={query}
      loaded={data !== undefined}
      rows={specs.length}
      empty={<NoReports kept={data?.coverage.stored_history ?? true} />}
    >
      <SpecStatRows specs={specs} fleet={!repo} />
    </List>
  )
}

const TestsList = ({
  repo,
  tab,
  spec,
}: {
  repo: string
  tab: 'tests' | 'flaky' | 'slowest'
  spec: string | undefined
}) => {
  const query = useE2eTestsInfiniteQuery({ ...useE2EScope(repo), sort: sortOf[tab], spec })
  const data = query.data?.pages[0]
  const rows = (query.data?.pages.flatMap((p) => p.tests) ?? []).filter(
    (t) => spec === undefined || t.spec === spec,
  )
  return (
    <List
      tab={tab}
      meta={
        data
          ? `${plural(spec ? rows.length : data.total, 'test')} in ${plural(data.coverage.runs, 'run')}`
          : undefined
      }
      query={query}
      loaded={data !== undefined}
      rows={rows.length}
      empty={
        tab === 'flaky' && data?.coverage.runs ? (
          <Empty title="No flaky test in this time range">
            No test passed on a retry, and no commit both failed and passed one.
          </Empty>
        ) : spec ? (
          <Empty title="No test of this spec in the time range" />
        ) : (
          <NoReports kept={data?.coverage.stored_history ?? true} />
        )
      }
      actions={
        spec ? (
          <Button
            variant="secondary"
            icon="x"
            onClick={() => go(href({ name: 'e2e', ...(repo ? { repo } : {}), tab }))}
          >
            {spec}
          </Button>
        ) : undefined
      }
    >
      <TestStatRows tests={rows} tab={tab} fleet={!repo} />
    </List>
  )
}

const Body = ({ repo, tab, spec }: { repo: string; tab: E2ETab; spec: string | undefined }) => {
  switch (tab) {
    case 'runs':
      return <RunsList repo={repo} />
    case 'specs':
      return <SpecsList repo={repo} />
    default:
      return <TestsList repo={repo} tab={tab} spec={spec} />
  }
}

type E2ERoute = Extract<Route, { name: 'e2e' }>

const Scope = ({ route }: { route: E2ERoute }) => {
  const repo = route.repo ?? ALL
  const tab = route.tab ?? 'runs'
  const { data: overview } = useOverview()
  const repos = useMemo(() => (overview?.repos ?? []).map((r) => r.repo).toSorted(), [overview])
  const options = useMemo<PickerOption[]>(
    () => [{ value: ALL, text: 'All repositories' }, ...repos.map((r) => ({ value: r, text: r }))],
    [repos],
  )
  const ids = tabIds(BASE, tab)
  const open = (next: { repo?: string; tab?: E2ETab }) =>
    go(
      href({
        name: 'e2e',
        ...((next.repo ?? repo) ? { repo: next.repo ?? repo } : {}),
        tab: next.tab ?? tab,
      }),
    )
  if (overview !== undefined && repos.length === 0)
    return (
      <Page title="End-to-end tests" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="End-to-end tests"
      subtitle="Browser tests of the followed repositories: what failed, what is flaky and what is slow, read from their Playwright and Cypress reports."
      width="wide"
      actions={
        <Picker
          label="Repository"
          triggerClassName={repo ? 'chip-btn is-set' : 'chip-btn'}
          trigger={
            <>
              <span className="chip-key">Repository</span>
              <span className="chip-value">{repo || 'All'}</span>
            </>
          }
          options={options}
          value={repo}
          searchable
          onSelect={(v) => open({ repo: v })}
        />
      }
    >
      <div className="page-body fill-host">
        <Overall key={repo} repo={repo} />
        <Tabs
          label="End-to-end sections"
          base={BASE}
          value={tab}
          tabs={e2eTabs.map((t) => ({ value: t, label: e2eTabLabel[t] }))}
          onChange={(t) => open({ tab: t })}
        />
        <div
          className="e2e-tab fill-host"
          role="tabpanel"
          id={ids.panel}
          aria-labelledby={ids.tab}
          key={`${repo}/${tab}`}
        >
          <Body repo={repo} tab={tab} spec={route.spec} />
        </div>
      </div>
    </Page>
  )
}

/** Browser tests over time for every followed repository or the one picked here, and the history of one test; it never opens a repository by itself. */
export const E2EPage = ({ route }: { route: E2ERoute }) =>
  route.repo && route.test ? <TestHistory repo={route.repo} test={route.test} /> : <Scope route={route} />
