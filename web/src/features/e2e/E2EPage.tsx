import { useMemo } from 'react'
import { go } from '../../app/navigate'
import { href, type E2ETab, type Route } from '../../app/route'
import { plural } from '../../lib/format'
import {
  Button,
  Empty,
  Page,
  Picker,
  SectionTabs,
  sectionOf,
  Stat,
  StatGrid,
  tabIds,
  type PickerOption,
  type TabSection,
} from '../../ui'
import '../bounded.css'
import { NoFollowedRepos } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { BadgeAction } from './BadgeDialog'
import { ms, share } from './derive'
import {
  useE2EScope,
  useE2eFleetInfiniteQuery,
  useE2eSpecsInfiniteQuery,
  useE2eTestsInfiniteQuery,
  type TestSort,
} from './e2eApi'
import './e2e.css'
import { ErrorsList, ErrorTests } from './ErrorsList'
import { grownText, suiteSize } from './size'
import { NoReports, rankedOver, StatList } from './StatList'
import { RunRows, SpecStatRows, TestStatRows } from './StatRows'
import { TestHistory } from './TestHistory'
import type { Coverage, E2EFleet, TrendDay } from './types'

const ALL = ''
const BASE = 'e2e'

const sections: TabSection<E2ETab>[] = [
  { value: 'runs', label: 'Runs' },
  { value: 'specs', label: 'Specs' },
  {
    value: 'tests',
    label: 'Tests',
    views: [
      { value: 'tests', label: 'Failing' },
      { value: 'flaky', label: 'Flaky' },
      { value: 'slowest', label: 'Slowest' },
    ],
  },
  { value: 'errors', label: 'Errors' },
]

const sortOf: Record<'tests' | 'flaky' | 'slowest', TestSort> = {
  tests: 'failing',
  flaky: 'flaky',
  slowest: 'slowest',
}

const csvName: Record<keyof typeof sortOf, string> = {
  tests: 'the tests',
  flaky: 'the flaky tests',
  slowest: 'the slowest tests',
}

const listText: Record<Exclude<E2ETab, 'errors'>, { title: string; info: string }> = {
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
    c.truncated ? 'older runs left out' : '',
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

const RunsList = ({ repo }: { repo: string }) => {
  const scope = useE2EScope(repo)
  const query = useE2eFleetInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const runs = query.data?.pages.flatMap((p) => p.runs) ?? []
  return (
    <StatList
      {...listText.runs}
      csv={{ path: 'e2e', params: scope, name: 'the runs' }}
      actions={repo ? <BadgeAction repo={repo} /> : undefined}
      meta={data ? coverageOf(data.coverage) : undefined}
      query={query}
      loaded={data !== undefined}
      rows={runs.length}
      empty={<NoReports kept={data?.coverage.stored_history ?? true} />}
    >
      <RunRows runs={runs} fleet={!repo} />
    </StatList>
  )
}

const SpecsList = ({ repo }: { repo: string }) => {
  const scope = useE2EScope(repo)
  const query = useE2eSpecsInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const specs = query.data?.pages.flatMap((p) => p.specs) ?? []
  return (
    <StatList
      {...listText.specs}
      csv={{ path: 'e2e/specs', params: scope, name: 'the specs' }}
      meta={data ? rankedOver(plural(data.total, 'spec'), data.coverage) : undefined}
      query={query}
      loaded={data !== undefined}
      rows={specs.length}
      empty={<NoReports kept={data?.coverage.stored_history ?? true} />}
    >
      <SpecStatRows specs={specs} fleet={!repo} />
    </StatList>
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
  const arg = { ...useE2EScope(repo), sort: sortOf[tab], spec }
  const query = useE2eTestsInfiniteQuery(arg)
  const data = query.data?.pages[0]
  const rows = (query.data?.pages.flatMap((p) => p.tests) ?? []).filter(
    (t) => spec === undefined || t.spec === spec,
  )
  return (
    <StatList
      {...listText[tab]}
      csv={{ path: 'e2e/tests', params: arg, name: csvName[tab] }}
      meta={data ? rankedOver(plural(spec ? rows.length : data.total, 'test'), data.coverage) : undefined}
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
    </StatList>
  )
}

type E2ERoute = Extract<Route, { name: 'e2e' }>

const Body = ({ repo, tab, route }: { repo: string; tab: E2ETab; route: E2ERoute }) => {
  switch (tab) {
    case 'runs':
      return <RunsList repo={repo} />
    case 'specs':
      return <SpecsList repo={repo} />
    case 'errors':
      return repo && route.error ? <ErrorTests repo={repo} error={route.error} /> : <ErrorsList repo={repo} />
    default:
      return <TestsList repo={repo} tab={tab} spec={route.spec} />
  }
}

const Scope = ({ route }: { route: E2ERoute }) => {
  const repo = route.repo ?? ALL
  const tab = route.tab ?? 'runs'
  const { data: overview } = useOverview()
  const repos = useMemo(() => (overview?.repos ?? []).map((r) => r.repo).toSorted(), [overview])
  const options = useMemo<PickerOption[]>(
    () => [{ value: ALL, text: 'All repositories' }, ...repos.map((r) => ({ value: r, text: r }))],
    [repos],
  )
  const ids = tabIds(BASE, sectionOf(sections, tab))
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
      <Page title="Browser tests" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Browser tests"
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
        <SectionTabs
          label="Browser test sections"
          base={BASE}
          value={tab}
          sections={sections}
          onChange={(t) => open({ tab: t })}
        />
        <div
          className="e2e-tab fill-host"
          role="tabpanel"
          id={ids.panel}
          aria-labelledby={ids.tab}
          key={`${repo}/${tab}/${route.error ?? ''}`}
        >
          <Body repo={repo} tab={tab} route={route} />
        </div>
      </div>
    </Page>
  )
}

/** Browser tests over time for every followed repository or the one picked here, and the history of one test; it never opens a repository by itself. */
export const E2EPage = ({ route }: { route: E2ERoute }) =>
  route.repo && route.test ? <TestHistory repo={route.repo} test={route.test} /> : <Scope route={route} />
