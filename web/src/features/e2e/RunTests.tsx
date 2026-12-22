import { Fragment, lazy, Suspense, useMemo, useState } from 'react'
import { useRunQuery, useRunTestsQuery, type RunKey } from '../../api/api'
import { go } from '../../app/navigate'
import { useLivePollMs } from '../../app/refresh'
import {
  href,
  replaceHash,
  runHref,
  testViews,
  useAddressShown,
  type TestsFocus,
  type TestView,
} from '../../app/route'
import { plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import type { RunSummary } from '../../model/types'
import {
  Button,
  Cell,
  CopyButton,
  Empty,
  ErrorState,
  MultiSelect,
  Note,
  SearchField,
  Segmented,
  Skeleton,
  Stat,
  StatGrid,
  Tip,
} from '../../ui'
import '../bounded.css'
import { isSurface, useSurfaces } from '../interface/sources'
import type { RunRoute } from '../run/tabs'
import { useE2EComparison } from './compareApi'
import { comparedWith } from './compareDerive'
import { comparisonForAI } from './compareForAI'
import { CompareView } from './CompareView'
import {
  carriedText,
  causesForAI,
  causesOf,
  facet,
  isAside,
  isFiltered,
  lanesOf,
  matches,
  missingText,
  ms,
  notesFor,
  notesText,
  outcomeLabel,
  specRows,
  viewOf,
  worstTests,
} from './derive'
import { CsvButton } from './csv'
import { READING_POLL_MS, useE2EReport, useE2eRunTestsQuery, useE2ETimeline } from './e2eApi'
import './e2e.css'
import { LiveSuite } from './LiveSuite'
import { isDue, liveView, suitesOf, type RunJob } from './liveView'
import { NoReport } from './NoReport'
import { joinRuns } from './joined'
import { MOST_ROWS, Waiting } from './parts'
import { LIVE, sourcesOf, UNIT } from './sources'
import {
  ALL_TOOLS,
  capital,
  fullReport,
  fullReportFor,
  listText,
  reportName,
  sentences,
  stackName,
  stackOf,
  unitOf,
  unitsText,
} from './stacks'
import { TestDetail } from './TestDetail'
import { CauseRows, SpecRows, TestRows } from './TestRows'
import { Timeline } from './Timeline'
import { outcomes, type E2EReport, type E2ERun, type E2ETest, type Framework } from './types'
import { UnitTests } from './UnitTests'
import { useSettled } from './useSettled'

const RunSurface = lazy(() => import('../interface/RunSurface').then((m) => ({ default: m.RunSurface })))

const DUE_POLL_MS = 30_000
const NO_FOCUS: TestsFocus = {}

type Words = { unit: string; units: string; tools: readonly Framework[] }

const viewLabel = (view: TestView, { units }: Words): string =>
  ({ causes: 'Causes', compare: 'Compare', specs: capital(units), tests: 'Tests', timeline: 'Timeline' })[
    view
  ]

const viewTitle = (view: TestView, { units }: Words): string =>
  ({
    causes: 'What broke',
    compare: 'Against the base',
    specs: capital(units),
    tests: 'All tests',
    timeline: 'Work by machine',
  })[view]

const viewInfo = (view: TestView, { unit, units, tools }: Words): string =>
  ({
    causes:
      'Failed attempts with the same error are one cause, with every test it broke under it. New means the newest earlier result on the base branch passed; known means it already failed there.',
    compare:
      'What this run did to the tests against its base: the newest earlier run of the same workflow with test reports on the branch the pull request goes into, or on the default branch. The states of the failures come from the same results, so they are the ones of the other views.',
    specs: `${tools.length > 1 && units === 'groups' ? `The ${unitsText(tools)} of the tools of this run` : `The ${units} of this run`} with the results of their tests, worst first. Open one to see its tests.`,
    tests: 'Every test of this run, worst result first and then the slowest.',
    timeline: `One lane per worker of each machine. A bar is one attempt, or one ${unit} when the report times ${units} only. The hatched part is time the worker had nothing to run; outside of it the machine had not started or was done. An even split is what each machine would take if all had the same work. Work that names an earlier attempt of the run was done in that attempt and is drawn from its start.`,
  })[view]

const share = (n: number, of: number): number => (of > 0 ? (100 * n) / of : 0)

type Shown = { run: E2ERun; tools: readonly E2ERun[] }

const flakyFigure = ({ run: { totals }, tools }: Shown) => {
  const blind = tools.filter((r) => r.totals.flaky === null)
  if (totals.flaky === null) {
    const [only] = tools
    const how = tools.length === 1 && only ? fullReport(only.framework) : ''
    return { off: `Not available. ${how || 'No report of this run tells if a test needed a retry.'}` }
  }
  const said = totals.flaky > 0 ? 'passed on a retry' : 'no test needed a retry to pass'
  return {
    value: String(totals.flaky),
    tone: totals.flaky > 0 ? ('warn' as const) : ('neutral' as const),
    sub:
      blind.length > 0 ? `${said}; not told by ${listText(blind.map((r) => stackName(r.framework)))}` : said,
  }
}

const Totals = ({ run, tools }: Shown) => {
  const t = run.totals
  const failed = run.tests.filter((x) => x.outcome === 'failed')
  const open = failed.filter((x) => !isAside(x))
  const fresh = open.filter((x) => x.failure === 'new').length
  const known = open.filter((x) => x.failure === 'known').length
  const broken = open.filter((x) => x.broken).length
  const aside = failed.length - open.length
  const ages = [
    fresh ? `${fresh} new` : '',
    known ? `${known} known` : '',
    aside ? `${aside} quarantined` : '',
  ]
  const said = [ages.filter(Boolean).join(', '), broken ? `${broken} broken` : ''].filter(Boolean)
  const never = tools
    .map((r) => {
      const n = r.specs.filter((s) => s.not_run_reason).length
      const { unit, units } = stackOf(r.framework)
      return n > 0 ? `${plural(n, unit, units)} never started` : ''
    })
    .filter(Boolean)
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="e2e-failed"
          title="Failed"
          info="Tests that failed on their last attempt. New means the newest earlier result on the base branch passed. A quarantined failure is counted and does not turn the figure red."
          value={String(t.failed)}
          tone={t.failed > aside ? 'danger' : 'neutral'}
          sub={t.failed === 0 || said.length === 0 ? `of ${plural(t.tests, 'test')}` : said.join('; ')}
        />
        <Stat
          id="e2e-flaky"
          title="Flaky"
          info="Tests that failed and then passed on a retry of this run."
          {...flakyFigure({ run, tools })}
        />
        <Stat
          id="e2e-passed"
          title="Passed"
          info="Tests that passed on their first attempt, of every test the report names."
          value={String(t.passed)}
          sub={`of ${plural(t.tests, 'test')}, ${Math.round(share(t.passed, t.tests))}%`}
        />
        <Stat
          id="e2e-idle"
          title="Skipped or not run"
          info="Skipped tests are left out on purpose. A test that was not run was planned, but the run ended before it."
          value={t.not_run === null ? String(t.skipped) : String(t.skipped + t.not_run)}
          sub={[
            t.not_run === null
              ? 'skipped; not run is not available'
              : `${t.skipped} skipped, ${t.not_run} not run`,
            ...never,
          ].join('; ')}
        />
      </StatGrid>
    </div>
  )
}

const NOTED = 2

const lacksOf = (r: E2ERun, going: boolean): string[] =>
  [
    missingText(r.shards, going),
    r.limited && stackOf(r.framework).browser
      ? sentences(`${reportName(r)} has no attempts, steps or media.`, fullReport(r.framework))
      : null,
    r.global_errors > 0
      ? `${plural(r.global_errors, 'error')} happened outside of any test, such as in a setup file: read the job log.`
      : null,
  ].filter((text) => text !== null)

const Notes = ({ run, tools, report }: Shown & { report: E2EReport }) => {
  const going = report.machines !== undefined
  const naming = (r: E2ERun, text: string): string =>
    tools.length > 1 ? `${stackName(r.framework)}: ${text}` : text
  const said = [
    ...tools.flatMap((r) => lacksOf(r, going).map((text) => naming(r, text))),
    ...notesText(notesFor(report.coverage, run.framework)),
  ]
  const rest = said.slice(NOTED)
  return (
    <>
      {said.length > 0 ? (
        <Note icon="alert" tone="warn">
          {said.slice(0, NOTED).join(' ')}{' '}
          {rest.length > 0 ? (
            <Tip tip={<span className="e2e-tip-text">{rest.join('\n')}</span>}>
              <span className="e2e-na">{plural(rest.length, 'more note')}</span>
            </Tip>
          ) : null}
        </Note>
      ) : null}
      {tools.map((r) => {
        const carried = carriedText(r)
        return carried ? (
          <Note key={r.framework} icon="info">
            {naming(r, carried)}
          </Note>
        ) : null
      })}
    </>
  )
}

type FilterProps = {
  run: E2ERun
  words: Words
  focus: TestsFocus
  onChange: (next: TestsFocus) => void
}

const without = (f: TestsFocus): TestsFocus => ({
  ...(f.tool ? { tool: f.tool } : {}),
  ...(f.view ? { view: f.view } : {}),
})

const Filters = ({ run, words, focus, onChange }: FilterProps) => {
  const shown = useAddressShown()
  const [text, setText] = useState(focus.q ?? '')
  if (shown && (focus.q ?? '') !== text) setText(focus.q ?? '')
  const have = outcomes.filter((o) => (run.totals[o] ?? 0) > 0)
  const projects = facet(run.tests.map((t) => t.project))
  const specs = facet(run.tests_cut > 0 ? run.specs.map((s) => s.path) : run.tests.map((t) => t.spec))
  const tags = facet(run.tests.flatMap((t) => t.tags))
  const set = (key: 'outcome' | 'project' | 'spec' | 'tag') => (value: string[]) =>
    onChange({ ...focus, [key]: value })
  return (
    <div className="e2e-filters" role="group" aria-label="Filters">
      {have.length > 1 ? (
        <MultiSelect
          label="Result"
          options={[...have]}
          labels={outcomeLabel}
          value={focus.outcome ?? []}
          onChange={set('outcome')}
        />
      ) : null}
      {projects.length > 1 ? (
        <MultiSelect
          label="Project"
          options={projects}
          value={focus.project ?? []}
          onChange={set('project')}
        />
      ) : null}
      {specs.length > 1 ? (
        <MultiSelect
          label={capital(words.unit)}
          options={specs}
          value={focus.spec ?? []}
          onChange={set('spec')}
        />
      ) : null}
      {tags.length > 0 ? (
        <MultiSelect label="Tag" options={tags} value={focus.tag ?? []} onChange={set('tag')} />
      ) : null}
      <SearchField
        label="Search tests"
        placeholder="Search tests"
        value={text}
        onChange={(q) => {
          setText(q)
          onChange({ ...focus, q })
        }}
      />
      {isFiltered(focus) ? (
        <Button
          variant="ghost"
          icon="x"
          onClick={() => {
            setText('')
            onChange(without(focus))
          }}
        >
          Clear
        </Button>
      ) : null}
    </div>
  )
}

type BrowserProps = {
  run: RunKey
  route: RunRoute
  report: E2EReport
  tool: E2ERun
  tools: readonly E2ERun[]
  focus: TestsFocus
  onFocus: (next: TestsFocus) => void
}

/** The tests of a run too big to list whole, as the server picks them; nothing is asked for while every test is here. */
const usePicked = (run: RunKey, tool: E2ERun, focus: TestsFocus, skip: boolean) => {
  const q = useSettled(focus.q ?? '')
  const { outcome, project, spec, tag } = focus
  return useE2eRunTestsQuery(
    {
      ...run,
      framework: tool.framework === ALL_TOOLS ? undefined : tool.framework,
      ...Object.fromEntries(Object.entries({ outcome, project, spec, tag }).filter(([, v]) => v?.length)),
      ...(q ? { q } : {}),
      limit: MOST_ROWS,
    },
    { skip },
  )
}

const Browser = ({ run, route, report, tool, tools, focus, onFocus }: BrowserProps) => {
  const room = useRoomForLists(48)
  const view = viewOf(tool, focus.view)
  const ids = tools.map((r) => r.framework)
  const words: Words = { ...unitOf(ids), tools: ids }
  const absent = tool.unavailable.includes('start_times')
    ? ids.length > 1
      ? 'No report of this run carries start times.'
      : fullReportFor(tool)
    : null
  const work = useE2ETimeline(run, view !== 'timeline' || absent !== null).currentData
  const comparison = useE2EComparison(run, view !== 'compare')
  const facts = useRunQuery(run).currentData?.run ?? run
  const cut = tool.tests_cut > 0
  const picked = usePicked(run, tool, focus, !cut || view !== 'tests')
  const tests = tool.tests.filter((t) => matches(t, focus))
  const kept = new Set(tests.map((t) => t.id))
  const link = (f: TestsFocus): string => runHref(route, { tab: 'tests', tests: f })
  const open = (id: string, attempt?: number): string =>
    link({ ...focus, test: id, ...(attempt === undefined ? {} : { retry: attempt }) })
  const toTest = (t: E2ETest): string => open(t.id)
  const causes = causesOf(tool.failure_groups, tests, cut && !isFiltered(focus))
  const held = new Set(tests.map((t) => `${t.framework} ${t.spec} ${t.project}`))
  const specs = specRows(
    tool.specs.filter((s) => !isFiltered(focus) || held.has(`${s.framework} ${s.path} ${s.project}`)),
    focus,
  )
  const none = (
    <Empty title="No test matches these filters">
      <Button variant="secondary" onClick={() => onFocus(without(focus))}>
        Clear filters
      </Button>
    </Empty>
  )
  const listed = (() => {
    if (!cut) return tests.length ? <TestRows tests={worstTests(tests)} to={toTest} tools={tools} /> : none
    const { currentData, isError, error, refetch } = picked
    if (isError && !currentData) return <ErrorState error={error} onRetry={() => void refetch()} />
    if (!currentData) return <Skeleton lines={12} />
    const { tests: first, total } = currentData
    return first.length ? <TestRows tests={first} total={total} to={toTest} tools={tools} /> : none
  })()
  const body = (() => {
    switch (view) {
      case 'causes':
        return causes.length ? (
          <CauseRows causes={causes} to={toTest} tools={tools} />
        ) : isFiltered(focus) ? (
          none
        ) : (
          <Empty title="Nothing failed">
            {tool.totals.flaky === null
              ? 'Whether a retry was needed is not available.'
              : 'No test failed or needed a retry.'}
          </Empty>
        )
      case 'compare':
        return (
          <CompareView report={tool} answer={comparison} focus={focus} to={(id) => open(id)} none={none} />
        )
      case 'specs':
        return specs.length ? (
          <SpecRows
            specs={specs}
            tools={ids}
            to={(path) => link({ ...focus, view: 'tests', spec: [path] })}
          />
        ) : (
          none
        )
      case 'timeline':
        return (
          <Timeline
            run={run}
            tools={tools}
            absent={absent}
            to={open}
            dimmed={(s) =>
              isFiltered(focus) && (s.test ? !kept.has(s.test) : !specs.some((x) => x.path === s.spec))
            }
          />
        )
      default:
        return listed
    }
  })()
  const drawn = work && lanesOf(work, tool.framework)
  const every = tool.totals.tests
  const found = cut ? picked.currentData?.total : tests.length
  const meta: Record<TestView, string> = {
    causes: plural(causes.length, 'cause'),
    compare: comparedWith(comparison.currentData, tool.framework),
    specs: plural(specs.length + (isFiltered(focus) ? 0 : tool.specs_cut), words.unit, words.units),
    tests: found === undefined ? '' : isFiltered(focus) ? `${found} of ${every}` : plural(found, 'test'),
    timeline: drawn && drawn.took !== null ? `${ms(drawn.took)} in all` : '',
  }
  return (
    <>
      <Totals run={tool} tools={tools} />
      <Notes run={tool} tools={tools} report={report} />
      <Filters run={tool} words={words} focus={focus} onChange={onFocus} />
      <Cell
        id="e2e-view"
        size={room ? 'fill' : 'grow'}
        body="list"
        scroll={room && view !== 'timeline'}
        title={viewTitle(view, words)}
        meta={meta[view]}
        info={viewInfo(view, words)}
        actions={
          <>
            <Segmented<TestView>
              label="View of the tests"
              value={view}
              options={testViews.map((v) => ({ value: v, label: viewLabel(v, words) }))}
              onChange={(v) => {
                document.querySelector('#e2e-view > .cell-body')?.scrollTo({ top: 0 })
                onFocus({ ...focus, view: v })
              }}
            />
            <CopyButton
              className="e2e-copy"
              text={() =>
                [
                  causesForAI(causes, tools, facts, location.href),
                  comparisonForAI(comparison.currentData, tool.framework),
                ]
                  .filter(Boolean)
                  .join('\n\n---\n\n')
              }
              subject="failures for AI"
              label="Copy failures for AI"
              disabled={causes.length === 0}
            />
            <CsvButton
              path="run/e2e"
              params={{ repo: run.repo, id: run.id, attempt: run.attempt }}
              name="the tests of this run"
            />
          </>
        }
      >
        <Fragment key={view}>{body}</Fragment>
      </Cell>
    </>
  )
}

type RunTestsProps = {
  run: RunKey
  state: Pick<RunSummary, 'status' | 'conclusion' | 'attempt'>
  route: RunRoute
  jobs: readonly RunJob[]
}

/** What the jobs of a run sent while they ran, apart for suites and single tests, and the report of its artifacts, asked again while one is due. */
const useSources = ({ run, state, jobs }: Omit<RunTestsProps, 'route'>) => {
  const over = state.status === 'completed'
  const sent = useRunTestsQuery(run)
  const all = sent.currentData?.jobs
  const suites = useMemo(() => suitesOf(all ?? []), [all])
  const dueMs = useLivePollMs(DUE_POLL_MS)
  const report = useE2EReport(run, ({ machines }) => {
    if (machines === undefined) return 0
    if (over) return READING_POLL_MS
    const now = Date.now()
    const due = suites.some((s) =>
      isDue(
        s,
        jobs.find((j) => j.id === s.job_id),
        machines,
        now,
      ),
    )
    return due ? dueMs : 0
  })
  const data = report.currentData
  const attempt = sent.currentData?.run_attempt || state.attempt
  const live = useMemo(
    () => liveView({ suites, report: data, jobs, attempt, over }),
    [suites, data, jobs, attempt, over],
  )
  const [watched, setWatched] = useState(false)
  if (!watched && !over && suites.length > 0) setWatched(true)
  return {
    over,
    report,
    live,
    watched,
    hasLive: suites.length > 0,
    unit: (all ?? []).filter((j) => j.suite === null),
    asking: !over && all === undefined && !sent.isError,
  }
}

/** The Tests tab of a run: what broke and if it is new, then the files, the tests and the work of each machine, with one test opened in place. A run with several tools opens on all of them together. While the run goes it opens on what its suites send live, and what each job said of its tests is a source beside both. */
export const RunTests = ({ run, state, route, jobs }: RunTestsProps) => {
  const { over, report, live, watched, hasLive, unit, asking } = useSources({ run, state, jobs })
  const focus = route.tests ?? NO_FOCUS
  const data = report.currentData
  const runs = useMemo(() => data?.runs ?? [], [data])
  const all = useMemo(() => joinRuns(runs), [runs])
  const onFocus = (next: TestsFocus) => replaceHash(runHref(route, { tab: 'tests', tests: next }))
  const unread = !data && (report.reading || !report.isError)
  const more = useSurfaces(run, unread ? null : runs.map((r) => r.framework))
  const {
    sources,
    source,
    live: showsLive,
  } = sourcesOf({ report: data, unread, over, watched, hasLive, hasUnit: unit.length > 0, more, focus })
  const wantsUnit = focus.tool === UNIT && unit.length > 0
  if (asking || (unread && !wantsUnit && !showsLive))
    return (
      <div className="pane pane-tests fill-host">
        <Cell title="Tests" size="fill" body="list">
          <Waiting
            reading={report.reading}
            lines={8}
            action={
              unit.length > 0 ? (
                <Button variant="secondary" onClick={() => onFocus({ tool: UNIT })}>
                  Tests by job
                </Button>
              ) : undefined
            }
          />
        </Cell>
      </div>
    )
  if (report.isError && !data && unit.length === 0 && !showsLive)
    return (
      <div className="pane pane-tests fill-host">
        <Cell title="Tests" size="fill">
          <ErrorState error={report.error} onRetry={() => void report.refetch()} />
        </Cell>
      </div>
    )
  const tool = source === ALL_TOOLS ? all : runs.find((r) => r.framework === source)
  const test = focus.test ? tool?.tests.find((t) => t.id === focus.test) : undefined
  const from = test && runs.find((r) => r.framework === test.framework)
  if (data && tool && test && from) {
    const { test: _test, retry, ...list } = focus
    return (
      <TestDetail
        run={run}
        report={from}
        among={tool}
        test={test}
        canRead={data.can_read_detail}
        jira={data.jira}
        retry={retry}
        back={href({ ...route, tests: list })}
        link={(id) => runHref(route, { tab: 'tests', tests: { ...list, test: id } })}
        onAttempt={(i) => onFocus({ ...list, test: test.id, retry: i })}
      />
    )
  }
  return (
    <div className="pane pane-tests fill-host">
      {sources.length > 1 && source && !focus.page ? (
        <Segmented
          label="Source of the tests"
          value={source}
          options={sources}
          onChange={(v) => onFocus(v === LIVE && !over ? {} : { tool: v })}
        />
      ) : null}
      {report.isError && !data && !report.reading ? (
        <Note
          icon="alert"
          tone="warn"
          action={
            <Button variant="secondary" onClick={() => void report.refetch()}>
              Try again
            </Button>
          }
        >
          The test reports of this run could not be read.
        </Note>
      ) : null}
      {focus.test && tool ? (
        <Note icon="info">The linked test is not in this run. It may have been renamed or left out.</Note>
      ) : null}
      {source && isSurface(source) ? (
        <Suspense
          fallback={
            <Cell title="Tests" size="fill" body="list">
              <Waiting reading={false} lines={8} />
            </Cell>
          }
        >
          <RunSurface source={source} run={run} route={route} report={data} focus={focus} onFocus={onFocus} />
        </Suspense>
      ) : source === LIVE ? (
        <LiveSuite view={live} over={over} route={route} focus={focus} onFocus={onFocus} />
      ) : data && tool ? (
        <Browser
          run={run}
          route={route}
          report={data}
          tool={tool}
          tools={source === ALL_TOOLS ? runs : [tool]}
          focus={focus}
          onFocus={onFocus}
        />
      ) : source === UNIT ? (
        <UnitTests
          run={run}
          jobs={unit}
          names={jobs}
          asked={route.job}
          onJob={(job) => go(runHref(route, { tab: 'tests', job, tests: { tool: UNIT } }))}
        />
      ) : !data && report.reading ? (
        <Cell title="Tests" size="fill" body="list">
          <Waiting reading lines={8} />
        </Cell>
      ) : (
        <NoReport run={{ ...state, repo: run.repo }} notes={data?.coverage ?? []} sent={hasLive} />
      )}
    </div>
  )
}
