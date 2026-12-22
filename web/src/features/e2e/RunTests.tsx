import { lazy, Suspense, useMemo, useState } from 'react'
import { useRunTestsQuery, type RunKey } from '../../api/api'
import { go } from '../../app/navigate'
import { useLivePollMs } from '../../app/refresh'
import { replaceHash, runHref, type TestsFocus } from '../../app/route'
import type { RunSummary } from '../../model/types'
import { AtTabsEnd, Button, Cell, ErrorState, Note, Segmented } from '../../ui'
import '../bounded.css'
import { isSurface, useSurfaces } from '../interface/sources'
import type { RunRoute } from '../run/tabs'
import { READING_POLL_MS, useE2EReport } from './e2eApi'
import './e2e.css'
import { joinRuns } from './joined'
import { LiveSuite } from './LiveSuite'
import { isDue, liveView, suitesOf, type RunJob } from './liveView'
import { NoReport } from './NoReport'
import { Waiting } from './parts'
import { Browser } from './RunBrowser'
import { LIVE, sourcesOf, UNIT } from './sources'
import { ALL_TOOLS } from './stacks'
import { UnitTests } from './UnitTests'

const RunSurface = lazy(() => import('../interface/RunSurface').then((m) => ({ default: m.RunSurface })))

const TABS = 'run'
const DUE_POLL_MS = 30_000
const NO_FOCUS: TestsFocus = {}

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

/** The Tests tab of a run: what broke and if it is new, then the files, the tests and the work of each machine, with one test open beside the list. A run with several tools opens on all of them together. While the run goes it opens on what its suites send live, and what each job said of its tests is a source beside both. */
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
  const lost = focus.test !== undefined && tool !== undefined && !tool.tests.some((t) => t.id === focus.test)
  return (
    <div className="pane pane-tests fill-host">
      {sources.length > 1 && source ? (
        <AtTabsEnd base={TABS}>
          <Segmented
            label="Source of the tests"
            value={source}
            options={sources}
            onChange={(v) => onFocus(v === LIVE && !over ? {} : { tool: v })}
          />
        </AtTabsEnd>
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
      {lost ? (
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
