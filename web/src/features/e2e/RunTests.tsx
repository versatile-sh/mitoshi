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
import { READING_POLL_MS, useE2EReport, useE2ETimeline } from './e2eApi'
import './e2e.css'
import { LiveSuite } from './LiveSuite'
import { isDue, liveView, suitesOf, type RunJob } from './liveView'
import { NoReport } from './NoReport'
import { fullReport, fullReportFor, Waiting } from './parts'
import { LIVE, sourcesOf, UNIT } from './sources'
import { TestDetail } from './TestDetail'
import { CauseRows, SpecRows, TestRows } from './TestRows'
import { Timeline } from './Timeline'
import { outcomes, type E2EReport, type E2ERun, type E2ETest } from './types'
import { UnitTests } from './UnitTests'

const RunSurface = lazy(() => import('../interface/RunSurface').then((m) => ({ default: m.RunSurface })))

const DUE_POLL_MS = 30_000
const NO_FOCUS: TestsFocus = {}

const viewLabel: Record<TestView, string> = {
  causes: 'Causes',
  compare: 'Compare',
  specs: 'Specs',
  tests: 'Tests',
  timeline: 'Timeline',
}

const viewTitle: Record<TestView, string> = {
  causes: 'What broke',
  compare: 'Against the base',
  specs: 'Spec files',
  tests: 'All tests',
  timeline: 'Work by machine',
}

const viewInfo: Record<TestView, string> = {
  causes:
    'Failed attempts with the same error are one cause, with every test it broke under it. New means the newest earlier result on the base branch passed; known means it already failed there.',
  compare:
    'What this run did to the tests against its base: the newest earlier run of the same workflow with test reports on the branch the pull request goes into, or on the default branch. The states of the failures come from the same results, so they are the ones of the other views.',
  specs:
    'Each spec file with the results of its tests over every project, worst first. Open one to see its tests.',
  tests: 'Every test of this run, worst result first and then the slowest.',
  timeline:
    'One lane per worker of each machine. A bar is one attempt, or one spec file when the report times specs only. The hatched part is time the worker had nothing to run; outside of it the machine had not started or was done. An even split is what each machine would take if all had the same work. Work that names an earlier attempt of the run was done in that attempt and is drawn from its start.',
}

const share = (n: number, of: number): number => (of > 0 ? (100 * n) / of : 0)

const Totals = ({ run }: { run: E2ERun }) => {
  const t = run.totals
  const failed = run.tests.filter((x) => x.outcome === 'failed')
  const fresh = failed.filter((x) => x.failure === 'new').length
  const known = failed.filter((x) => x.failure === 'known').length
  const ages = [fresh ? `${fresh} new` : '', known ? `${known} known` : ''].filter(Boolean).join(', ')
  const broken = failed.filter((x) => x.broken).length
  const never = run.specs.filter((s) => s.not_run_reason).length
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="e2e-failed"
          title="Failed"
          info="Tests that failed on their last attempt. New means the newest earlier result on the base branch passed."
          value={String(t.failed)}
          tone={t.failed > 0 ? 'danger' : 'neutral'}
          sub={
            t.failed === 0
              ? `of ${plural(t.tests, 'test')}`
              : [ages, broken ? `${broken} broken` : ''].filter(Boolean).join(', ') ||
                `of ${plural(t.tests, 'test')}`
          }
        />
        <Stat
          id="e2e-flaky"
          title="Flaky"
          info="Tests that failed and then passed on a retry of this run."
          {...(t.flaky === null
            ? { off: `Not available. ${fullReport[run.framework]}` }
            : {
                value: String(t.flaky),
                tone: t.flaky > 0 ? ('warn' as const) : ('neutral' as const),
                sub: t.flaky > 0 ? 'passed on a retry' : 'no test needed a retry to pass',
              })}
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
          sub={
            (t.not_run === null
              ? 'skipped; not run is not available'
              : `${t.skipped} skipped, ${t.not_run} not run`) +
            (never ? `; ${plural(never, 'spec file')} never started` : '')
          }
        />
      </StatGrid>
    </div>
  )
}

const NOTED = 2

const Notes = ({ run, report }: { run: E2ERun; report: E2EReport }) => {
  const said = [
    missingText(run.shards, report.machines !== undefined),
    run.limited ? `A JUnit file has no attempts, steps or media. ${fullReport[run.framework]}` : null,
    run.global_errors > 0
      ? `${plural(run.global_errors, 'error')} happened outside of any test, such as in a setup file: read the job log.`
      : null,
    ...notesText(notesFor(report.coverage, run.framework)),
  ].filter((t) => t !== null)
  const rest = said.slice(NOTED)
  const carried = carriedText(run)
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
      {carried ? <Note icon="info">{carried}</Note> : null}
    </>
  )
}

type FilterProps = { run: E2ERun; focus: TestsFocus; onChange: (next: TestsFocus) => void }

const without = (f: TestsFocus): TestsFocus => ({
  ...(f.tool ? { tool: f.tool } : {}),
  ...(f.view ? { view: f.view } : {}),
})

const Filters = ({ run, focus, onChange }: FilterProps) => {
  const shown = useAddressShown()
  const [text, setText] = useState(focus.q ?? '')
  if (shown && (focus.q ?? '') !== text) setText(focus.q ?? '')
  const have = outcomes.filter((o) => (run.totals[o] ?? 0) > 0)
  const projects = facet(run.tests.map((t) => t.project))
  const specs = facet(run.tests.map((t) => t.spec))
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
        <MultiSelect label="Spec" options={specs} value={focus.spec ?? []} onChange={set('spec')} />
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
  focus: TestsFocus
  onFocus: (next: TestsFocus) => void
}

const Browser = ({ run, route, report, tool, focus, onFocus }: BrowserProps) => {
  const room = useRoomForLists(48)
  const view = viewOf(tool, focus.view)
  const absent = tool.unavailable.includes('start_times') ? fullReportFor(tool) : null
  const work = useE2ETimeline(run, view !== 'timeline' || absent !== null).currentData
  const comparison = useE2EComparison(run, view !== 'compare')
  const facts = useRunQuery(run).currentData?.run ?? run
  const tests = tool.tests.filter((t) => matches(t, focus))
  const kept = new Set(tests.map((t) => t.id))
  const link = (f: TestsFocus): string => runHref(route, { tab: 'tests', tests: f })
  const open = (id: string, attempt?: number): string =>
    link({ ...focus, test: id, ...(attempt === undefined ? {} : { retry: attempt }) })
  const toTest = (t: E2ETest): string => open(t.id)
  const causes = causesOf(tool.failure_groups, tests)
  const specs = specRows(
    tool.specs.filter(
      (s) => !isFiltered(focus) || tests.some((t) => t.spec === s.path && t.project === s.project),
    ),
    focus,
  )
  const none = (
    <Empty title="No test matches these filters">
      <Button variant="secondary" onClick={() => onFocus(without(focus))}>
        Clear filters
      </Button>
    </Empty>
  )
  const body = (() => {
    switch (view) {
      case 'causes':
        return causes.length ? (
          <CauseRows causes={causes} to={toTest} run={tool} />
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
          <SpecRows specs={specs} to={(path) => link({ ...focus, view: 'tests', spec: [path] })} />
        ) : (
          none
        )
      case 'timeline':
        return (
          <Timeline
            run={run}
            tool={tool}
            absent={absent}
            to={open}
            dimmed={(s) =>
              isFiltered(focus) && (s.test ? !kept.has(s.test) : !specs.some((x) => x.path === s.spec))
            }
          />
        )
      default:
        return tests.length ? <TestRows tests={worstTests(tests)} to={toTest} run={tool} /> : none
    }
  })()
  const drawn = work && lanesOf(work, tool.framework)
  const meta: Record<TestView, string> = {
    causes: plural(causes.length, 'cause'),
    compare: comparedWith(comparison.currentData, tool.framework),
    specs: plural(specs.length, 'spec'),
    tests: isFiltered(focus) ? `${tests.length} of ${tool.tests.length}` : plural(tests.length, 'test'),
    timeline: drawn && drawn.took !== null ? `${ms(drawn.took)} in all` : '',
  }
  return (
    <>
      <Totals run={tool} />
      <Notes run={tool} report={report} />
      <Filters run={tool} focus={focus} onChange={onFocus} />
      <Cell
        id="e2e-view"
        size={room ? 'fill' : 'grow'}
        body="list"
        scroll={room && view !== 'timeline'}
        title={viewTitle[view]}
        meta={meta[view]}
        info={viewInfo[view]}
        actions={
          <>
            <Segmented<TestView>
              label="View of the tests"
              value={view}
              options={testViews.map((v) => ({ value: v, label: viewLabel[v] }))}
              onChange={(v) => {
                document.querySelector('#e2e-view > .cell-body')?.scrollTo({ top: 0 })
                onFocus({ ...focus, view: v })
              }}
            />
            <CopyButton
              className="e2e-copy"
              text={() =>
                [
                  causesForAI(causes, tool, facts, location.href),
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

/** What the jobs of a run sent while they ran, apart for browser suites and other tests, and the report of its artifacts, asked again while one is due. */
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

/** The Tests tab of a run: what broke and if it is new, then the specs, the tests and the work of each machine, with one test opened in place. While the run goes it opens on what its browser suites send live, and unit tests reported by the jobs are a source beside both. */
export const RunTests = ({ run, state, route, jobs }: RunTestsProps) => {
  const { over, report, live, watched, hasLive, unit, asking } = useSources({ run, state, jobs })
  const focus = route.tests ?? NO_FOCUS
  const data = report.currentData
  const runs = data?.runs ?? []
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
                  Unit tests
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
  const tool = runs.find((r) => r.framework === source)
  const test = focus.test ? tool?.tests.find((t) => t.id === focus.test) : undefined
  if (data && tool && test) {
    const { test: _test, retry, ...list } = focus
    return (
      <TestDetail
        run={run}
        report={tool}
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
          The browser test reports of this run could not be read.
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
        <Browser run={run} route={route} report={data} tool={tool} focus={focus} onFocus={onFocus} />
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
