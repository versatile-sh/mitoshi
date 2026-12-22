import type { Mode } from '../../model/types'
import { lazy, Suspense, useState, type KeyboardEvent } from 'react'
import { useLiveRun } from '../../api/live'
import { poll, useRunAttemptsQuery, useRunQuery } from '../../api/api'
import { go as navigate } from '../../app/navigate'
import { useLivePollMs } from '../../app/refresh'
import { href, replaceHash } from '../../app/route'
import { duration, plural } from '../../lib/format'
import { isFailedConclusion, isFailedItem } from '../../model/conclusion'
import { useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  isModalOpen,
  LinkButton,
  Note,
  RouteLink,
  Skeleton,
  SectionTabs,
  sectionOf,
  tabIds,
  type TabSection,
} from '../../ui'
import { DiagnosisCell } from '../diagnosis/DiagnosisCell'
import { useDiagnosisQuery } from '../diagnosis/api'
import { JobLogs } from '../joblog/JobLogs'
import { JobSection } from '../joblog/JobSection'
import { drift, isFailed, jobs, pickJob } from './derive'
import { Insights } from './Insights'
import { JobDetail } from './JobDetail'
import { JobsList } from './JobsList'
import { attemptRoute, baselineOf, compareRoute, liveAttempt } from './attempts'
import { Compare } from './Compare'
import { RunHead } from './RunHead'
import { RunArtifacts } from './Artifacts'
import { RunWorkflow } from './WorkflowFile'
import { RunStale } from './RunStale'
import { RunSummary } from './RunSummary'
import { Shards, worstFirst } from './Shards'
import {
  failureLogJob,
  paneOf,
  resolveTab,
  runTabLabel,
  withJob,
  withPane,
  withGraphJob,
  withTab,
  type RunRoute,
  type RunTab,
} from './tabs'
import { Timeline } from './Timeline'
import { jobKey } from './timeline'
import './run.css'
import { GuidedEmpty, routeAction } from '../onboarding/empty'

const go = (next: RunRoute): void => navigate(href(next))

const RunTests = lazy(() => import('../e2e/RunTests').then((m) => ({ default: m.RunTests })))
const BrowserFailures = lazy(() =>
  import('../e2e/BrowserFailures').then((m) => ({ default: m.BrowserFailures })),
)

const BASE = 'run'

const loadingContext: Record<RunTab, string> = {
  summary: 'Fetching run timing, job outcomes and analysis.',
  graph: 'Fetching jobs and steps for the elapsed-time graph.',
  jobs: 'Fetching the job list, step timings and log selection.',
  insights: 'Fetching analysis results and finding severity.',
  failures: 'Checking failed jobs and delivery problems.',
  tests: 'Reading the test reports of this run.',
  shards: 'Fetching shard timings and balance analysis.',
  compare: 'Fetching both attempts to compare.',
  workflow: 'Fetching the workflow file at the run commit.',
  artifacts: 'Fetching the artifacts this run uploaded.',
}

/** Run details with attempt-specific jobs, analysis and diagnostics. */
export const RunPage = ({ route, mode }: { route: RunRoute; mode: Mode }) => {
  const key = { repo: route.repo, id: route.id, attempt: route.attempt }
  const { currentData: view, isLoading, isError } = useRunQuery(key, { refetchOnMountOrArgChange: true })
  const history = useRunAttemptsQuery({ repo: route.repo, id: route.id })
  const attempts = history.currentData?.attempts ?? []
  const baseline =
    route.tab === 'compare' && view ? baselineOf(attempts, view.run.attempt, route.vs) : undefined
  useLiveRun({ ...key, attempt: liveAttempt(key.attempt, baseline) })
  const now = useNow(baseline || view?.run.status === 'completed' ? null : 1000)
  const [withQueue, setWithQueue] = useState(false)
  const diagnosisMs = useLivePollMs(15000)
  const diagnosis = useDiagnosisQuery(key, {
    ...poll(!view || view.run.status === 'completed' || mode === 'demo' ? 0 : diagnosisMs),
  })

  if (isLoading || !view)
    return (
      <>
        <main className="page">
          {isError ? (
            <Cell title="Run">
              <GuidedEmpty
                title="This run could not be loaded"
                why="It may be private to you, deleted, or the link is wrong."
                action={routeAction(
                  { name: 'repo', repo: route.repo, tab: 'runs' },
                  'Open the repository runs',
                )}
              />
            </Cell>
          ) : (
            <Cell
              size="fill"
              title={`Loading ${runTabLabel[resolveTab(route, true)].toLowerCase()}`}
              meta={`${route.repo} · run id ${route.id} · ${route.attempt > 0 ? `attempt ${route.attempt}` : 'latest attempt'}`}
            >
              <p className="run-loading-context">{loadingContext[resolveTab(route, true)]}</p>
              <Skeleton lines={route.tab === 'graph' || route.tab === 'jobs' ? 5 : 3} />
            </Cell>
          )}
        </main>
      </>
    )

  const d = drift(view, now)
  const all = jobs(view)
  const sets = view.shards ?? []
  const unbalanced = worstFirst(sets).filter((s) => !s.balanced).length
  const findings = view.analysis.findings ?? []
  const failures = diagnosis.currentData?.failures ?? []
  const delivery = diagnosis.currentData?.delivery ?? []
  const failedRun = isFailedConclusion(view.run.conclusion) || all.some(isFailed)
  const opensOnFailures = isFailedItem(view.run)
  const tab = resolveTab(route, sets.length > 0, opensOnFailures)
  const job = pickJob(view, route.job)

  const onTab = (t: RunTab) => {
    if (t !== 'compare') go(withTab(route, t, job?.id, opensOnFailures))
  }
  const choose = (id: number) => go(withJob(route, id, paneOf(route, job?.id)))
  const onAttempt = (n: number, latest: number) => go(attemptRoute(route, n, latest, tab))
  const openJob = (id: number) => go(withJob(route, id))
  const picked = route.job === undefined ? undefined : all.find((j) => j.id === route.job)
  const pick = (id: number | undefined) => replaceHash(href(withGraphJob(route, id)))
  const togglePick = (id: number) => pick(id === picked?.id ? undefined : id)
  const closePick = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'Escape' || !picked || isModalOpen()) return
    if (!(e.target instanceof Node) || !e.currentTarget.contains(e.target)) return
    e.preventDefault()
    document.querySelector<HTMLElement>(`[data-tl-key="${jobKey(picked.id)}"]`)?.focus()
    pick(undefined)
  }

  const sections: TabSection<RunTab>[] = [
    { value: 'summary', label: runTabLabel.summary },
    {
      value: 'jobs',
      label: runTabLabel.jobs,
      count: all.length,
      views: [
        { value: 'jobs', label: 'List' },
        { value: 'graph', label: runTabLabel.graph },
        ...(sets.length > 0
          ? [{ value: 'shards' as const, label: runTabLabel.shards, count: unbalanced }]
          : []),
        ...(view.run.workflow_path ? [{ value: 'workflow' as const, label: runTabLabel.workflow }] : []),
      ],
    },
    { value: 'failures', label: runTabLabel.failures, count: failures.length },
    { value: 'insights', label: runTabLabel.insights, count: findings.length },
    { value: 'tests', label: runTabLabel.tests },
    ...(tab === 'compare' ? [{ value: 'compare' as const, label: runTabLabel.compare }] : []),
    ...(view.run.provider === 'github'
      ? [{ value: 'artifacts' as const, label: runTabLabel.artifacts }]
      : []),
  ]

  const logJob = failureLogJob(
    all,
    route,
    failures.map((f) => f.job_id),
  )
  const deep = logJob !== undefined && route.job === logJob.id && Boolean(route.step || route.line)

  const pane = (() => {
    switch (tab) {
      case 'compare':
        return (
          <div className="pane fill-host">
            {baseline ? (
              <Compare view={view} baseline={baseline} />
            ) : history.isLoading ? (
              <Skeleton />
            ) : (
              <Note>Two attempts are needed to compare this run.</Note>
            )}
          </div>
        )
      case 'graph':
        return (
          <div className={`panel-frame pane-graph${picked ? ' has-detail' : ''}`} onKeyDown={closePick}>
            <Timeline
              view={view}
              drift={d}
              selected={picked?.id ?? null}
              onSelect={togglePick}
              withQueue={withQueue}
              onQueue={setWithQueue}
            />
            {picked ? (
              <JobDetail key={picked.id} view={view} job={picked} drift={d} onClose={() => pick(undefined)} />
            ) : null}
          </div>
        )
      case 'jobs':
        return (
          <div className="panel-frame pane-jobs">
            <JobsList id="jobs-master" view={view} drift={d} selected={job?.id ?? null} onSelect={choose} />
            {job ? (
              <JobSection
                key={`${job.id}:${route.step ?? ''}:${route.line ?? ''}`}
                view={view}
                job={job}
                drift={d}
                mode={mode}
                focus={route}
                pane={paneOf(route, job.id)}
                onPane={(p) => go(withPane(route, job.id, p))}
              />
            ) : null}
          </div>
        )
      case 'insights':
        return (
          <div className="pane">
            <Insights view={view} onOpenJob={openJob} />
          </div>
        )
      case 'failures': {
        const clean =
          diagnosis.currentData !== undefined && !failedRun && failures.length === 0 && delivery.length === 0
        return (
          <div className="panel-frame pane-failures">
            {clean ? (
              <Cell id="run-healthy" title="No failed jobs" size="fill">
                <div className="run-healthy">
                  {view.run.status !== 'completed' || !all.length ? (
                    <Badge tone="neutral">{all.length ? 'In progress' : 'No jobs reported'}</Badge>
                  ) : (
                    <Badge tone="ok">Jobs passed</Badge>
                  )}
                  <p>{plural(all.length, 'job')} reported. No delivery problems detected.</p>
                  {view.run.status !== 'completed' ? (
                    <p className="muted">This run is still active. Diagnosis updates as jobs finish.</p>
                  ) : null}
                  <div className="run-healthy-actions">
                    <RouteLink to={href(withTab(route, 'jobs'))}>Inspect jobs</RouteLink>
                    <RouteLink to={href(withTab(route, 'insights'))}>Review insights</RouteLink>
                  </div>
                  <Suspense>
                    <BrowserFailures run={key} />
                  </Suspense>
                </div>
              </Cell>
            ) : (
              <DiagnosisCell view={view} mode={mode} />
            )}
            {logJob ? (
              <Cell
                id="failure-log"
                size="fill"
                title={`${logJob.name} log`}
                meta={logJob.duration_s ? duration(logJob.duration_s) : undefined}
                info="The raw log of the failed job. Pick a failure on the left to jump to its line."
                actions={
                  logJob.url ? (
                    <LinkButton href={logJob.url} icon="external" external label="Open job on GitHub" />
                  ) : undefined
                }
              >
                <JobLogs
                  key={`${logJob.id}:${route.step ?? ''}:${route.line ?? ''}`}
                  view={view}
                  job={logJob}
                  drift={d}
                  mode={mode}
                  focus={deep ? route : {}}
                  link={{ tab: 'failures' }}
                />
              </Cell>
            ) : null}
          </div>
        )
      }
      case 'tests':
        return (
          <Suspense
            fallback={
              <Cell title={runTabLabel.tests} size="fill" body="list">
                <Skeleton lines={8} />
              </Cell>
            }
          >
            <RunTests run={key} state={view.run} route={route} jobs={all} />
          </Suspense>
        )
      case 'shards':
        return (
          <div className="pane fill-host">
            <Shards view={view} />
          </div>
        )
      case 'workflow':
        return (
          <div className="pane fill-host">
            <RunWorkflow run={key} />
          </div>
        )
      case 'artifacts':
        return (
          <div className="pane fill-host">
            <RunArtifacts run={key} />
          </div>
        )
      default:
        return (
          <RunSummary view={view} route={route} drift={d} selected={job?.id ?? null} onSelect={openJob} />
        )
    }
  })()

  const ids = tabIds(BASE, sectionOf(sections, tab))

  return (
    <>
      <main className="page run-page">
        <RunHead
          view={view}
          attempts={attempts}
          baseline={baseline}
          onCompare={(a, b) => go(compareRoute(route, a, b))}
          onAttempt={onAttempt}
        />
        <RunStale running={view.run.status !== 'completed' && !baseline} />
        <SectionTabs label="Run sections" base={BASE} value={tab} sections={sections} onChange={onTab} />
        <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="run-panel" key={tab}>
          {pane}
        </div>
      </main>
    </>
  )
}
