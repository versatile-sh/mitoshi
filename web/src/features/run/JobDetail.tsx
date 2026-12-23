import { useEffect, useLayoutEffect, useRef } from 'react'
import { href, type JobPane, type LogFocus } from '../../app/route'
import { useMedia } from '../../lib/media'
import type { JobView, Mode, RunView } from '../../model/types'
import { Segmented } from '../../ui'
import { LinksOut } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { hasLogs, neverRan } from '../joblog/api'
import { JobLogs } from '../joblog/JobLogs'
import { LiveTests, useRunningCount } from '../livetests/LiveTests'
import { Detail, STACKED } from './Detail'
import { JobFindings } from './JobFindings'
import { findingsOfJob } from './jobFacts'
import { JobSteps } from './JobSteps'
import { asItRan } from './kept'
import { RanBefore } from './RanBefore'
import { isKept } from './derive'
import { isPipelineView, paneOf, withFailure, type RunRoute } from './tabs'
import './detail.css'

const counted = (name: string, n: number): string => (n > 0 ? `${name} ${n}` : name)

export type JobDetailProps = {
  view: RunView
  job: JobView
  drift: number
  mode: Mode
  route: RunRoute
  picked: boolean
  closes?: boolean
  onPane: (pane: JobPane, at?: Pick<LogFocus, 'step' | 'line'>) => void
  onClose: () => void
}

/** The panel of one job, the same beside the list, the canvas and the timeline: its steps, its log, what the checks found in it and its tests. A step opens its log in this panel, and the list of steps is where it was when the reader comes back. */
export const JobDetail = ({
  view,
  job,
  drift,
  mode,
  route,
  picked,
  closes = false,
  onPane,
  onClose,
}: JobDetailProps) => {
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const stacked = useMedia(STACKED)
  const views = useRef<HTMLDivElement>(null)
  const left = useRef(0)
  const scrolled = useRef<number | null>(0)
  const read = useRef(false)
  const logs = hasLogs(view.run.provider) && !neverRan(job)
  const asked = paneOf(route, job.id)
  const pane = asked === 'logs' && !logs ? 'steps' : asked
  const here = route.job === job.id
  const at: LogFocus = {
    ...(here && route.step ? { step: route.step } : {}),
    ...(here && route.line ? { line: route.line } : {}),
  }
  const findings = findingsOfJob(view.analysis.findings ?? [], job)
  const running = useRunningCount(run, job.id)
  const scroller = () =>
    views.current?.closest('.cell, .drawer-frame')?.querySelector<HTMLElement>('.cell-body, .drawer-body')
  const show = (next: JobPane, place?: Pick<LogFocus, 'step' | 'line'>) => {
    scrolled.current = scroller()?.scrollTop ?? 0
    if (pane === 'steps') left.current = scrolled.current
    read.current = place !== undefined
    onPane(next, place)
  }
  useLayoutEffect(
    function keepThePlace() {
      const wanted = pane === 'steps' ? left.current : 0
      const box = scrolled.current === wanted ? null : scroller()
      if (box) box.scrollTop = wanted
      scrolled.current = null
    },
    [pane],
  )
  useEffect(
    function readOnInTheSwitch() {
      if (read.current)
        views.current?.querySelector<HTMLElement>('input:checked, select')?.focus({ preventScroll: true })
      read.current = false
    },
    [pane],
  )
  const detail = (
    <Detail
      id="job"
      title={job.name}
      data={job}
      picked={picked}
      closes={closes}
      onClose={onClose}
      views={
        <div className="job-views" ref={views}>
          <Segmented<JobPane>
            label="What to show of this job"
            value={pane}
            onChange={(p) => show(p)}
            options={[
              { value: 'steps', label: 'Steps' },
              ...(logs ? [{ value: 'logs' as const, label: 'Log' }] : []),
              { value: 'findings', label: counted('Findings', findings.length) },
              { value: 'tests', label: counted('Tests', running) },
            ]}
          />
        </div>
      }
      tools={
        <LinksOut
          on="job"
          values={{ ...runValues(view.run), job_id: job.id, job: job.name, runner: job.runner_name }}
          href={job.url}
          label="Open job on GitHub"
        />
      }
    >
      {pane === 'logs' ? (
        <JobLogs
          key={`${at.step ?? ''}:${at.line ?? ''}`}
          view={view}
          job={job}
          focus={at}
          link={{ tab: isPipelineView(route.tab) ? route.tab : 'jobs', pane: 'logs' }}
          onSteps={() => show('steps')}
        />
      ) : pane === 'findings' ? (
        <JobFindings findings={findings} repo={run.repo} running={job.status !== 'completed'} />
      ) : pane === 'tests' ? (
        <LiveTests run={run} job={job.id} />
      ) : (
        <JobSteps
          view={view}
          job={asItRan(job)}
          before={isKept(job) ? <RanBefore job={job} route={route} shown={view.run.attempt} /> : undefined}
          drift={drift}
          mode={mode}
          toFailure={(id) => href(withFailure(route, id, job.id))}
          onOpen={(place) => show('logs', place)}
        />
      )}
    </Detail>
  )
  if (stacked) return detail
  return (
    <aside className="job-detail" id="job-detail" aria-label={`Job ${job.name}`}>
      {detail}
    </aside>
  )
}
