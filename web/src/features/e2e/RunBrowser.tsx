import { Fragment, useEffect } from 'react'
import { useRunQuery, type RunKey } from '../../api/api'
import { runHref, type TestsFocus, type TestView } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { Button, Drawer, Empty, ErrorState, MenuItem, Skeleton } from '../../ui'
import type { RunRoute } from '../run/tabs'
import { useE2EComparison } from './compareApi'
import { comparisonForAI } from './compareForAI'
import { comparedOrder, CompareView } from './CompareView'
import { saveCsv } from './csv'
import {
  causesForAI,
  causesOf,
  isFiltered,
  matches,
  specRows,
  titleOf,
  viewOf,
  worstTests,
  type Cause,
  type SpecRow,
} from './derive'
import { useE2eRunTestsQuery } from './e2eApi'
import './opened.css'
import { MOST_ROWS } from './parts'
import { Notes, Totals } from './RunTotals'
import { ALL_TOOLS, fullReportFor, unitOf } from './stacks'
import { TestDetail } from './TestDetail'
import { CauseRows, SpecRows, TestRows, type SpecSource } from './TestRows'
import { TestsBar, unfiltered, viewTitle, type Words } from './TestsBar'
import { Timeline } from './Timeline'
import type { E2EReport, E2ERun, E2ETest } from './types'
import { useSettled } from './useSettled'

const LIST = 'e2e-view'
const BESIDE = '(min-width: 72rem)'

export type BrowserProps = {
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
  const query = {
    ...Object.fromEntries(
      Object.entries({ outcome, project, spec, tag }).flatMap(([k, v]) => (v?.length ? [[k, v]] : [])),
    ),
    ...(q ? { q } : {}),
  }
  const answer = useE2eRunTestsQuery(
    {
      ...run,
      framework: tool.framework === ALL_TOOLS ? undefined : tool.framework,
      ...query,
      limit: MOST_ROWS,
    },
    { skip },
  )
  return { ...answer, query }
}

const CopyFailures = ({ text, disabled }: { text: () => string; disabled: boolean }) => {
  const [copied, copy] = useClipboard()
  return (
    <MenuItem icon={copied ? 'check' : 'copy'} disabled={disabled} onSelect={() => void copy(text())}>
      {copied ? 'Copied' : 'Copy failures for AI'}
    </MenuItem>
  )
}

type Drawn = {
  causes: readonly Cause[]
  specs: readonly SpecRow[]
  listed: readonly E2ETest[]
  tests: readonly E2ETest[]
  compared: () => string[]
}

const bySpec = ({ specs, listed }: Drawn): E2ETest[] => {
  const inside = new Map<string, E2ETest[]>()
  for (const t of listed) {
    const key = `${t.framework} ${t.spec}`
    const same = inside.get(key)
    if (same) same.push(t)
    else inside.set(key, [t])
  }
  return specs.flatMap((s) => inside.get(`${s.framework} ${s.path}`) ?? [])
}

const compared = ({ tests, compared: ids }: Drawn): E2ETest[] => {
  const byId = new Map(tests.map((t) => [t.id, t]))
  return ids().flatMap((id) => byId.get(id) ?? [])
}

const inOrder: Record<TestView, (drawn: Drawn) => readonly E2ETest[]> = {
  causes: ({ causes }) => causes.flatMap((c) => c.tests),
  compare: compared,
  specs: bySpec,
  tests: ({ listed }) => listed,
  timeline: ({ listed }) => listed,
}

const useOpenInSight = (id: string | undefined): void => {
  useEffect(
    function keepOpenTestInSight() {
      if (id === undefined) return
      document.querySelector(`#${LIST} tr.is-open`)?.scrollIntoView({ block: 'nearest' })
    },
    [id],
  )
}

/** The tests of a run as a list with the test that is open beside it, or over it where the window is narrow: the first failure is open from the start, so its error and its picture need no click. */
export const Browser = ({ run, route, report, tool, tools, focus, onFocus }: BrowserProps) => {
  const wide = useMedia(BESIDE)
  const view = viewOf(tool, focus.view)
  const ids = tools.map((r) => r.framework)
  const words: Words = { ...unitOf(ids), tools: ids }
  const absent = tool.unavailable.includes('start_times')
    ? ids.length > 1
      ? 'No report of this run carries start times.'
      : fullReportFor(tool)
    : null
  const comparison = useE2EComparison(run, view !== 'compare')
  const facts = useRunQuery(run).currentData?.run ?? run
  const cut = tool.tests_cut > 0
  const picked = usePicked(run, tool, focus, !cut || view !== 'tests')
  const tests = tool.tests.filter((t) => matches(t, focus))
  const kept = new Set(tests.map((t) => t.id))
  const { test: _test, retry: _retry, ...list } = focus
  const link = (f: TestsFocus): string => runHref(route, { tab: 'tests', tests: f })
  const open = (id: string, attempt?: number): string =>
    link({ ...list, test: id, ...(attempt === undefined ? {} : { retry: attempt }) })
  const toTest = (t: E2ETest): string => open(t.id)
  const causes = causesOf(tool.failure_groups, tests, cut && !isFiltered(focus))
  const held = new Set(tests.map((t) => `${t.framework} ${t.spec} ${t.project}`))
  const specs = specRows(
    tool.specs.filter((s) => !isFiltered(focus) || held.has(`${s.framework} ${s.path} ${s.project}`)),
    focus,
  )
  const source: SpecSource = cut ? { cut, run, query: picked.query } : { cut, tests }
  const listed = cut ? (picked.currentData?.tests ?? []) : worstTests(tests)
  const order = inOrder[view]({
    causes,
    specs,
    listed,
    tests: tool.tests,
    compared: () => comparedOrder(tool, comparison.currentData, focus),
  })
  const beside = wide && view !== 'timeline'
  const id = focus.test ?? (beside ? order[0]?.id : undefined)
  const test = id === undefined ? undefined : tool.tests.find((t) => t.id === id)
  const from = test && tools.find((r) => r.framework === test.framework)
  useOpenInSight(beside ? test?.id : undefined)
  const none = (
    <Empty title="No test matches these filters">
      <Button variant="secondary" onClick={() => onFocus(unfiltered(focus))}>
        Clear filters
      </Button>
    </Empty>
  )
  const row = { to: toTest, tools, open: beside ? test?.id : undefined }
  const every = (() => {
    if (!cut) return listed.length ? <TestRows tests={listed} {...row} /> : none
    const { currentData, isError, error, refetch } = picked
    if (isError && !currentData) return <ErrorState error={error} onRetry={() => void refetch()} />
    if (!currentData) return <Skeleton lines={12} />
    return currentData.tests.length ? (
      <TestRows tests={currentData.tests} total={currentData.total} {...row} />
    ) : (
      none
    )
  })()
  const body = (() => {
    switch (view) {
      case 'causes':
        return causes.length ? (
          <CauseRows causes={causes} {...row} />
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
          <CompareView
            report={tool}
            answer={comparison}
            focus={focus}
            to={(at) => open(at)}
            open={row.open}
            none={none}
          />
        )
      case 'specs':
        return specs.length ? (
          <SpecRows
            key={isFiltered(focus) ? 'narrowed' : 'whole'}
            specs={specs}
            source={source}
            narrowed={isFiltered(focus)}
            {...row}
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
        return every
    }
  })()
  const found = cut && view === 'tests' ? picked.currentData?.total : tests.length
  const count = found === undefined ? '' : `${found} of ${plural(tool.totals.tests, 'test')}`
  const close = () => onFocus(list)
  const opened =
    test && from ? (
      <TestDetail
        run={run}
        report={from}
        among={order}
        test={test}
        canRead={report.can_read_detail}
        jira={report.jira}
        retry={focus.test ? focus.retry : undefined}
        link={(to) => open(to)}
        onAttempt={(i) => onFocus({ ...list, test: test.id, retry: i })}
        {...(beside ? {} : { onClose: close })}
      />
    ) : null
  return (
    <>
      <Totals run={tool} tools={tools} focus={focus} link={link} />
      <Notes run={tool} tools={tools} report={report} />
      <TestsBar
        run={tool}
        words={words}
        focus={focus}
        onChange={onFocus}
        view={view}
        onView={(v) => {
          document.querySelector(`#${LIST} > .cell-body`)?.scrollTo({ top: 0 })
          onFocus({ ...list, view: v })
        }}
        count={count}
        menu={(shut) => (
          <>
            <CopyFailures
              disabled={causes.length === 0}
              text={() =>
                [
                  causesForAI(causes, tools, facts, location.href),
                  comparisonForAI(comparison.currentData, tool.framework),
                ]
                  .filter(Boolean)
                  .join('\n\n---\n\n')
              }
            />
            <MenuItem
              icon="download"
              onSelect={() => {
                shut()
                saveCsv({ path: 'run/e2e', params: { repo: run.repo, id: run.id, attempt: run.attempt } })
              }}
            >
              Save the tests as CSV
            </MenuItem>
          </>
        )}
      />
      <div className={beside && opened ? 'panel-frame e2e-split has-test' : 'panel-frame e2e-split'}>
        <section id={LIST} className="cell" data-panel-size="fill" aria-label={viewTitle(view, words)}>
          <div className={view === 'timeline' ? 'cell-body' : 'cell-body e2e-list'}>
            <Fragment key={view}>{body}</Fragment>
          </div>
        </section>
        {beside && opened ? (
          <section className="cell" data-panel-size="fill" aria-label="The open test">
            {opened}
          </section>
        ) : null}
      </div>
      {beside ? null : (
        <Drawer
          open={opened !== null && focus.test !== undefined}
          onClose={close}
          label={test ? `Test ${titleOf(test)}` : 'Test'}
          side="end"
          className="e2e-drawer"
        >
          <div className="drawer-frame">{opened}</div>
        </Drawer>
      )}
    </>
  )
}
