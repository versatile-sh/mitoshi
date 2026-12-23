import type { Mode } from '../../model/types'
import { Suspense, useState, type KeyboardEvent } from 'react'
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
  isModalOpen,
  Note,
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
import { jobs, lanes, pickJob } from './derive'
import { STACKED } from './Detail'
import { Failures } from './Failures'
import { keptOpen } from './groups'
import { Insights } from './Insights'
import { JobDetail } from './JobDetail'
import { JobsList } from './JobsList'
import { attemptRoute, baselineOf, compareRoute, liveAttempt } from './attempts'
import { JobCanvas } from './canvas/Canvas'
import { lastPipelineView, rememberPipelineView } from './canvas/lastView'
import { Compare } from './Compare'
import { Moving } from './Moving'
import { RunHead } from './RunHead'
import { RunArtifacts } from './Artifacts'
import { RunWorkflow } from './WorkflowFile'
import { RunSummary } from './RunSummary'
import { Shards, worstFirst } from './Shards'
import {
  isPipelineView,
  paneOf,
  pipelineLabel,
  resolveTab,
  runTabLabel,
  withJob,
  withPane,
  withPipelineJob,
  withTab,
  withTabAlone,
  withoutJob,
  type RunRoute,
  type RunTab,
} from './tabs'
import { useTabsAhead } from './tabsAhead'
import { Timeline } from './Timeline'
import { jobKey } from './timeline'
import './run.css'
import { GuidedEmpty, routeAction } from '../onboarding/empty'

const go = (next: RunRoute): void => navigate(href(next))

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
  const aim = useTabsAhead(key, view)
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

  const all = jobs(view)
  const sets = view.shards ?? []
  const unbalanced = worstFirst(sets).filter((s) => !s.balanced).length
  const findings = view.analysis.findings ?? []
  const failures = splitQuarantined(problemsOf(diagnosis.currentData?.failures ?? [], all)).active
  const opensOnFailures = isFailedItem(view.run)
  const tab = resolveTab(route, sets.length > 0, opensOnFailures)
  const job = pickJob(view, route.job)

  const onTab = (t: RunTab) => {
    if (isPipelineView(t)) rememberPipelineView(t)
    if (t === 'compare') return
    go(stacked ? withTabAlone(route, t, opensOnFailures) : withTab(route, t, job?.id, opensOnFailures))
  }
  const choose = (id: number) => {
    const groups = keptOpen({ open: route.open ?? [], shut: route.shut ?? [] }, lanes(view), job?.id ?? null)
    go(withJob({ ...route, ...groups }, id, paneOf(route, job?.id)))
  }
  const showPane = (id: number) => (pane: JobPane, at?: Pick<LogFocus, 'step' | 'line'>) =>
    go(withPane(route, id, pane, at))
  const onAttempt = (n: number, latest: number) => go(attemptRoute(route, n, latest, tab))
  const openJob = (id: number) => go(withJob(route, id))
  const picked = route.job === undefined ? undefined : all.find((j) => j.id === route.job)
  const pick = (id: number | undefined, step?: number) => {
    const next = withPipelineJob(route, id, step, paneOf(route, picked?.id))
    if (picked) replacePlace(href(next))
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
              <JobCanvas view={view} picked={picked?.id ?? null} onPick={togglePick} />
            ) : (
              <Timeline
                view={view}
                selected={picked?.id ?? null}
                onSelect={togglePick}
                withQueue={withQueue}
                onQueue={setWithQueue}
                withCaches
              />
            )}
            {picked ? (
              <Moving view={picked.status === 'completed' ? null : view}>
                {(d) => (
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
                )}
              </Moving>
            ) : null}
          </div>
        )
      case 'jobs':
        return (
          <div className="panel-frame pane-jobs">
            <Moving view={view}>
              {(d) => (
                <JobsList
                  id="jobs-master"
                  view={view}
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
        return <RunSummary view={view} route={route} onSelect={openJob} />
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
