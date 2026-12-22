import type { Mode } from '../../model/types'
import { lazy, Suspense, useState, type KeyboardEvent } from 'react'
import { useLiveRun } from '../../api/live'
import { poll, useRunAttemptsQuery, useRunQuery } from '../../api/api'
import { go as navigate } from '../../app/navigate'
import { useLivePollMs, useOpenRun } from '../../app/refresh'
import { href, replaceHash, type JobPane, type LogFocus } from '../../app/route'
import { duration, plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { isFailedConclusion, isFailedItem } from '../../model/conclusion'
import { useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  isModalOpen,
  LinkButton,
  Note,
  Page,
  PageBars,
  PanelSkeleton,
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
import { drift, isFailed, jobs, pickJob } from './derive'
import { STACKED } from './Detail'
import { Insights } from './Insights'
import { JobDetail } from './JobDetail'
import { JobsList } from './JobsList'
import { attemptRoute, baselineOf, compareRoute, liveAttempt } from './attempts'
import { JobCanvas } from './canvas/Canvas'
import { lastPipelineView, rememberPipelineView } from './canvas/lastView'
import { Compare } from './Compare'
import { RunHead } from './RunHead'
import { RunArtifacts } from './Artifacts'
import { RunWorkflow } from './WorkflowFile'
import { RunSummary } from './RunSummary'
import { Shards, worstFirst } from './Shards'
import {
  failureLogJob,
  isPipelineView,
  paneOf,
  pipelineLabel,
  resolveTab,
  runTabLabel,
  withJob,
  withPane,
  withPipelineJob,
  withTab,
  withoutJob,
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

/** Run details with attempt-specific jobs, analysis and diagnostics. */
export const RunPage = ({ route, mode }: { route: RunRoute; mode: Mode }) => {
  const key = { repo: route.repo, id: route.id, attempt: route.attempt }
  const { currentData: view, isError } = useRunQuery(key, { refetchOnMountOrArgChange: true })
  const history = useRunAttemptsQuery({ repo: route.repo, id: route.id })
  const attempts = history.currentData?.attempts ?? []
  const baseline =
    route.tab === 'compare' && view ? baselineOf(attempts, view.run.attempt, route.vs) : undefined
  const goesOn = view !== undefined && view.run.status !== 'completed' && !baseline
  useLiveRun({ ...key, attempt: liveAttempt(key.attempt, baseline) })
  useOpenRun(key, goesOn)
  const now = useNow(baseline || view?.run.status === 'completed' ? null : 1000)
  const [withQueue, setWithQueue] = useState(true)
  const stacked = useMedia(STACKED)
  const diagnosisMs = useLivePollMs(15000)
  const diagnosis = useDiagnosisQuery(key, {
    ...poll(!view || view.run.status === 'completed' || mode === 'demo' ? 0 : diagnosisMs),
  })

  if (!view)
    return isError ? (
      <main className="page">
        <Cell title="Run">
          <GuidedEmpty
            title="This run could not be loaded"
            why="It may be private to you, deleted, or the link is wrong."
            action={routeAction({ name: 'repo', repo: route.repo, tab: 'runs' }, 'Open the repository runs')}
          />
        </Cell>
      </main>
    ) : (
      <Page
        title="Run"
        subtitle={`${route.repo} · run id ${route.id} · ${route.attempt > 0 ? `attempt ${route.attempt}` : 'latest attempt'}`}
      >
        <PanelSkeleton />
      </Page>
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
    if (isPipelineView(t)) rememberPipelineView(t)
    if (t !== 'compare') go(withTab(route, t, job?.id, opensOnFailures))
  }
  const choose = (id: number) => go(withJob(route, id, paneOf(route, job?.id)))
  const showPane = (id: number) => (pane: JobPane, at?: Pick<LogFocus, 'step' | 'line'>) =>
    go(withPane(route, id, pane, at))
  const onAttempt = (n: number, latest: number) => go(attemptRoute(route, n, latest, tab))
  const openJob = (id: number) => go(withJob(route, id))
  const picked = route.job === undefined ? undefined : all.find((j) => j.id === route.job)
  const pick = (id: number | undefined, step?: number) => {
    const next = withPipelineJob(route, id, step, paneOf(route, picked?.id))
    if (picked) replaceHash(href(next))
    else go(next)
  }
  const togglePick = (id: number, step?: number) =>
    pick(id === picked?.id && step === undefined ? undefined : id, step)
  const closePick = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'Escape' || !picked || isModalOpen()) return
    if (!(e.target instanceof Node) || !e.currentTarget.contains(e.target)) return
    e.preventDefault()
    ;[
      ...document.querySelectorAll<HTMLElement>(
        `[data-tl-key="${jobKey(picked.id)}"], #run-canvas [data-job="${picked.id}"]`,
      ),
    ]
      .at(-1)
      ?.focus()
    pick(undefined)
  }

  const sections: TabSection<RunTab>[] = [
    { value: 'summary', label: runTabLabel.summary },
    {
      value: isPipelineView(tab) ? tab : lastPipelineView(),
      label: pipelineLabel,
      views: [
        { value: 'canvas', label: runTabLabel.canvas },
        { value: 'graph', label: runTabLabel.graph },
      ],
    },
    {
      value: 'jobs',
      label: runTabLabel.jobs,
      count: all.length,
      views: [
        { value: 'jobs', label: 'List' },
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
      case 'canvas':
      case 'graph':
        return (
          <div className={`panel-frame pane-graph${picked ? ' has-detail' : ''}`} onKeyDown={closePick}>
            {tab === 'canvas' ? (
              <JobCanvas view={view} drift={d} picked={picked?.id ?? null} onPick={togglePick} />
            ) : (
              <Timeline
                view={view}
                drift={d}
                selected={picked?.id ?? null}
                onSelect={togglePick}
                withQueue={withQueue}
                onQueue={setWithQueue}
                withCaches
              />
            )}
            {picked ? (
              <JobDetail
                key={picked.id}
                view={view}
                job={picked}
                drift={d}
                mode={mode}
                route={route}
                picked
                closes
                onPane={showPane(picked.id)}
                onClose={() => pick(undefined)}
              />
            ) : null}
          </div>
        )
      case 'jobs':
        return (
          <div className="panel-frame pane-jobs">
            <JobsList
              id="jobs-master"
              view={view}
              drift={d}
              selected={(stacked ? picked : job)?.id ?? null}
              onSelect={choose}
            />
            {job ? (
              <JobDetail
                key={job.id}
                view={view}
                job={job}
                drift={d}
                mode={mode}
                route={route}
                picked={picked !== undefined}
                onPane={showPane(job.id)}
                onClose={() => replaceHash(href(withoutJob(route)))}
              />
            ) : null}
          </div>
        )
      case 'insights':
        return <Insights view={view} route={route} />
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
    <main className="page run-page">
      <PageBars>
        <RunHead
          view={view}
          attempts={attempts}
          baseline={baseline}
          onCompare={(a, b) => go(compareRoute(route, a, b))}
          onAttempt={onAttempt}
        />
        <SectionTabs label="Run sections" base={BASE} value={tab} sections={sections} onChange={onTab} />
      </PageBars>
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="run-panel" key={tab}>
        {pane}
      </div>
    </main>
  )
}
