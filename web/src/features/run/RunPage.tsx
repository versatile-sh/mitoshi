import { useState } from 'react'
import { useLiveRun } from '../../api/live'
import { useRunQuery } from '../../api/api'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href, useHash, type Route } from '../../app/route'
import { selectJob } from '../../app/uiSlice'
import { duration } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Header, LivePill } from '../../shell/Header'
import { Cell, Empty, LinkButton, Note, Skeleton, Switch, Tabs, tabIds, type TabItem } from '../../ui'
import { CanvasView } from '../canvas/CanvasView'
import { useRunViewPref, ViewToggle } from '../canvas/viewPref'
import { DiagnosisCell } from '../diagnosis/DiagnosisCell'
import { useDiagnosisQuery } from '../diagnosis/api'
import { JobLogs } from '../logs/JobLogs'
import { JobSection } from '../logs/JobSection'
import { drift, isFailed, jobs, pickJob } from './derive'
import { InsightList, Insights, topInsights } from './Insights'
import { JobsList } from './JobsList'
import { RunHead } from './RunHead'
import { RunStats } from './RunStats'
import { Shards, worstFirst } from './Shards'
import { resolveTab, tabHash, type RunTab } from './tabs'
import { Timeline } from './Timeline'
import './run.css'

type RunRoute = Extract<Route, { name: 'run' }>

const BASE = 'run'
const TOP = 3

export const RunPage = ({ route, mode }: { route: RunRoute; mode: string }) => {
  const dispatch = useAppDispatch()
  const key = { repo: route.repo, id: route.id, attempt: route.attempt }
  const { data: view, isLoading, isError } = useRunQuery(key)
  const live = useLiveRun(key)
  const now = useNow()
  const hash = useHash()
  const selected = useAppSelector((s) => s.ui.selectedJob)
  const [layout, setLayout] = useRunViewPref()
  const [withQueue, setWithQueue] = useState(false)
  const diagnosis = useDiagnosisQuery(key, {
    skip: !view,
    pollingInterval: !view || view.run.status === 'completed' || mode === 'demo' ? 0 : 15000,
  })

  const crumbs = (
    <>
      <a href={href({ name: 'runs', repo: route.repo })}>{route.repo}</a>
      <span className="sep">/</span>
      <span aria-current="page" className="mono">
        #{route.id}
      </span>
    </>
  )

  if (isLoading || !view)
    return (
      <>
        <Header crumbs={crumbs} live={<LivePill state={live} mode={mode} />} />
        <main className="page">
          {isError ? (
            <Cell title="Run">
              <Empty title="This run could not be loaded">
                It may be private to you, deleted, or the link is wrong.
              </Empty>
            </Cell>
          ) : (
            <Cell title="Run">
              <Skeleton lines={6} />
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
  const failures = diagnosis.data?.failures ?? []
  const delivery = diagnosis.data?.delivery ?? []
  const failedRun =
    view.run.conclusion === 'failure' || view.run.conclusion === 'timed_out' || all.some(isFailed)
  const tab = resolveTab(hash, route, sets.length > 0)
  const job = pickJob(view, route.job ?? selected)
  const top = topInsights(view, TOP)

  const go = (t: RunTab) => {
    location.hash = tabHash(route, t)
  }
  const choose = (id: number) => {
    dispatch(selectJob(id))
    if (route.job || route.step || route.line) location.hash = tabHash(route, tab)
  }
  const openJob = (id: number) => {
    dispatch(selectJob(id))
    go('jobs')
  }

  const tabs: TabItem<RunTab>[] = [
    { value: 'summary', label: 'Summary' },
    { value: 'pipeline', label: 'Pipeline' },
    { value: 'jobs', label: 'Jobs', count: all.length },
    { value: 'insights', label: 'Insights', count: findings.length },
    { value: 'failures', label: 'Failures', count: failures.length },
    ...(sets.length > 0 ? [{ value: 'shards' as const, label: 'Shards', count: unbalanced }] : []),
  ]

  const logJob = all.find((j) => j.id === route.job) ?? (route.job ? undefined : all.find(isFailed))
  const deep = logJob !== undefined && route.job === logJob.id && Boolean(route.step || route.line)

  const pane = (() => {
    switch (tab) {
      case 'pipeline':
        return (
          <div className="pane pane-pipeline">
            <div className="pane-bar">
              {layout === 'timeline' ? (
                <Switch label="Include queue" checked={withQueue} onChange={setWithQueue} />
              ) : null}
              <ViewToggle value={layout} onChange={setLayout} />
            </div>
            {layout === 'canvas' ? (
              <CanvasView view={view} drift={d} />
            ) : (
              <Timeline
                view={view}
                drift={d}
                selected={job?.id ?? null}
                onSelect={openJob}
                withQueue={withQueue}
              />
            )}
          </div>
        )
      case 'jobs':
        return (
          <div className="pane pane-split pane-jobs">
            <JobsList
              id="jobs-master"
              view={view}
              drift={d}
              selected={job?.id ?? null}
              onSelect={choose}
              fill
            />
            {job ? (
              <JobSection
                key={`${job.id}:${route.step ?? ''}:${route.line ?? ''}`}
                view={view}
                job={job}
                drift={d}
                mode={mode}
                focus={route}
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
          diagnosis.data !== undefined && !failedRun && failures.length === 0 && delivery.length === 0
        return (
          <div className={`pane pane-split pane-failures${logJob ? '' : ' is-single'}`}>
            <div className="fail-pane">
              {clean ? (
                <Note icon="check">No failures and no delivery problems in this run.</Note>
              ) : (
                <DiagnosisCell view={view} mode={mode} />
              )}
            </div>
            {logJob ? (
              <Cell
                id="failure-log"
                span="full"
                scroll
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
                />
              </Cell>
            ) : null}
          </div>
        )
      }
      case 'shards':
        return (
          <div className="pane">
            <Shards view={view} />
          </div>
        )
      default:
        return (
          <div className="pane">
            <RunStats view={view} drift={d} />
            <section className="overview-row">
              <div className={`overview${top.length ? ' has-top' : ''}`}>
                <JobsList
                  id="jobs-summary"
                  view={view}
                  drift={d}
                  selected={job?.id ?? null}
                  onSelect={openJob}
                />
                {top.length ? (
                  <Cell
                    id="top-insights"
                    span="full"
                    title="Top insights"
                    meta={`${top.length} of ${findings.length}`}
                    info="The findings that matter most, worst first. Each shows where the run is now, where it could be, and what to do."
                    actions={
                      findings.length > top.length ? (
                        <LinkButton href={tabHash(route, 'insights')}>All {findings.length}</LinkButton>
                      ) : undefined
                    }
                    menu={{ data: top }}
                  >
                    <InsightList list={top} onOpenJob={openJob} />
                  </Cell>
                ) : null}
              </div>
              {top.length ? null : (
                <Note icon="check">No insights for this run: every check that had its data passed.</Note>
              )}
            </section>
          </div>
        )
    }
  })()

  const ids = tabIds(BASE, tab)

  return (
    <>
      <Header crumbs={crumbs} live={<LivePill state={live} mode={mode} />} />
      <main className="page run-page">
        <RunHead view={view} />
        <Tabs label="Run sections" base={BASE} value={tab} tabs={tabs} onChange={go} />
        <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="run-panel" key={tab}>
          {pane}
        </div>
      </main>
    </>
  )
}
