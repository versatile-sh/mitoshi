import type { Mode } from '../../model/types'
import { Suspense, useState } from 'react'
import { useLiveRun } from '../../api/live'
import { poll, useRunAttemptsQuery, useRunQuery } from '../../api/api'
import { replacePlace } from '../../app/address'
import { go as navigate } from '../../app/navigate'
import { RunTests } from '../../app/pages'
import { useLivePollMs, useOpenRun } from '../../app/refresh'
import { href, type JobPane, type LogFocus } from '../../app/route'
import { useMedia } from '../../lib/media'
import { isFailedItem } from '../../model/conclusion'
import {
  Cell,
  Page,
  PageBars,
  PanelSkeleton,
  Skeleton,
  SectionTabs,
  sectionOf,
  tabIds,
  type TabSection,
} from '../../ui'
import { useDiagnosisQuery } from '../diagnosis/api'
import { problemsOf, splitQuarantined } from '../diagnosis/derive'
import { hasWorkflowFile, isFailed, jobOf, jobs, pickJob } from './derive'
import { STACKED } from './Detail'
import { Failures } from './Failures'
import { keptOpen } from './groups'
import { Insights } from './Insights'
import { JobDetail } from './JobDetail'
import { JobsList } from './JobsList'
import { listedLanes } from './kept'
import { attemptRoute, baselineOf, compareRoute, liveAttempt } from './attempts'
import { lastPipelineView, rememberPipelineView } from './canvas/lastView'
import { Compare } from './Compare'
import { Moving } from './Moving'
import { NoRun } from './NoRun'
import { Pipeline } from './Pipeline'
import { RunHead } from './RunHead'
import { RunArtifacts } from './Artifacts'
import { RunWorkflow } from './WorkflowFile'
import { RunSummary } from './RunSummary'
import { Shards } from './Shards'
import {
  isPipelineView,
  paneOf,
  pipelineLabel,
  resolveTab,
  runTabLabel,
  withJob,
  withPane,
  withTab,
  withTabAlone,
  withoutJob,
  type RunRoute,
  type RunTab,
} from './tabs'
import { useTabsAhead } from './tabsAhead'
import './run.css'

const go = (next: RunRoute): void => navigate(href(next))

const BASE = 'run'

/** Run details with attempt-specific jobs, analysis and diagnostics. */
export const RunPage = ({ route, mode }: { route: RunRoute; mode: Mode }) => {
  const key = { repo: route.repo, id: route.id, attempt: route.attempt }
  const { currentData: view, isError, error, refetch } = useRunQuery(key, { refetchOnMountOrArgChange: true })
  const history = useRunAttemptsQuery({ repo: route.repo, id: route.id })
  const attempts = history.currentData?.attempts ?? []
  const baseline =
    route.tab === 'compare' && view ? baselineOf(attempts, view.run.attempt, route.vs) : undefined
  const goesOn = view !== undefined && view.run.status !== 'completed' && !baseline
  useLiveRun({ ...key, attempt: liveAttempt(key.attempt, baseline) })
  useOpenRun(key, goesOn)
  const aim = useTabsAhead(key, view, route.tab)
  const [withQueue, setWithQueue] = useState(true)
  const stacked = useMedia(STACKED)
  const diagnosisMs = useLivePollMs(15000)
  const diagnosis = useDiagnosisQuery(
    { ...key, attempt: view?.run.attempt ?? key.attempt },
    { skip: !view, ...poll(view?.run.status === 'completed' || mode === 'demo' ? 0 : diagnosisMs) },
  )

  if (!view)
    return isError ? (
      <main className="page">
        <Cell title="Run">
          <NoRun repo={route.repo} error={error} onRetry={() => void refetch()} />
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

  const all = view.jobs ?? []
  const split = (view.shards ?? []).length > 0
  const findings = view.analysis.findings ?? []
  const failures = splitQuarantined(problemsOf(diagnosis.currentData?.failures ?? [], all)).active
  const explained = diagnosis.currentData !== undefined || diagnosis.isError || !all.some(isFailed)
  const opensOnFailures = isFailedItem(view.run)
  const filed = hasWorkflowFile(view.run)
  const tab = resolveTab(route, split, opensOnFailures, filed)
  const job = pickJob(view, route.job)

  const onTab = (t: RunTab) => {
    if (isPipelineView(t)) rememberPipelineView(t)
    if (t === 'compare') return
    go(stacked ? withTabAlone(route, t, opensOnFailures) : withTab(route, t, job?.id, opensOnFailures))
  }
  const choose = (id: number) => {
    const groups = keptOpen(
      { open: route.open ?? [], shut: route.shut ?? [] },
      listedLanes(view, attempts),
      job?.id ?? null,
    )
    go(withJob({ ...route, ...groups }, id, paneOf(route, job?.id)))
  }
  const showPane = (id: number) => (pane: JobPane, at?: Pick<LogFocus, 'step' | 'line'>) =>
    go(withPane(route, id, pane, at))
  const onAttempt = (n: number, latest: number) => go(attemptRoute(route, n, latest, tab))
  const picked = jobOf(view, route.job)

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
      count: jobs(view).length,
      views: [
        { value: 'jobs', label: 'List' },
        ...(split ? [{ value: 'shards' as const, label: runTabLabel.shards }] : []),
        ...(filed ? [{ value: 'workflow' as const, label: runTabLabel.workflow }] : []),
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

  const pane = (() => {
    switch (tab) {
      case 'compare':
        return (
          <div className="pane fill-host">
            <Compare view={view} baseline={baseline} reading={history.isLoading} />
          </div>
        )
      case 'canvas':
      case 'graph':
        return (
          <Pipeline
            view={view}
            mode={mode}
            route={route}
            onRoute={(next, instead) => (instead ? replacePlace(href(next)) : go(next))}
            withQueue={withQueue}
            onQueue={setWithQueue}
          />
        )
      case 'jobs':
        return (
          <div className="panel-frame pane-jobs">
            <Moving view={view}>
              {(d) => (
                <JobsList
                  id="jobs-master"
                  view={view}
                  attempts={attempts}
                  drift={d}
                  selected={(stacked ? picked : job)?.id ?? null}
                  onSelect={choose}
                />
              )}
            </Moving>
            {job ? (
              <Moving view={job.status === 'completed' ? null : view}>
                {(d) => (
                  <JobDetail
                    key={job.id}
                    view={view}
                    job={job}
                    drift={d}
                    mode={mode}
                    route={route}
                    picked={picked !== undefined}
                    onPane={showPane(job.id)}
                    onClose={() => replacePlace(href(withoutJob(route)))}
                  />
                )}
              </Moving>
            ) : null}
          </div>
        )
      case 'insights':
        return <Insights view={view} route={route} />
      case 'failures':
        return <Failures view={view} route={route} diagnosis={diagnosis} />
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
            <Shards view={view} route={route} />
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
        return <RunSummary view={view} route={route} failures={explained ? failures : null} />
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
        <SectionTabs
          label="Run sections"
          base={BASE}
          value={tab}
          sections={sections}
          onChange={onTab}
          onAim={aim}
        />
      </PageBars>
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="run-panel" key={tab}>
        {pane}
      </div>
    </main>
  )
}
