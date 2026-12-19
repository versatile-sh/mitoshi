import { useEffect, useRef } from 'react'
import type { JobPane, LogFocus } from '../../app/route'
import type { JobView, RunView, Mode } from '../../model/types'
import { Cell, LinkButton, Segmented } from '../../ui'
import { duration } from '../../lib/format'
import { JobPanel } from '../run/JobPanel'
import { LiveTests, useRunningCount } from '../livetests/LiveTests'
import { JobLogs } from './JobLogs'
import './logs.css'

const LINK = { tab: 'jobs', pane: 'logs' } as const

const LOG_PROVIDERS = new Set(['github', 'local'])

const logsServed = (provider: string): boolean => LOG_PROVIDERS.has(provider)

export const JobSection = ({
  view,
  job,
  drift,
  mode,
  focus,
  pane,
  onPane,
}: {
  view: RunView
  job: JobView
  drift: number
  mode: Mode
  focus: LogFocus
  pane: JobPane
  onPane: (pane: JobPane) => void
}) => {
  const deep = focus.job === job.id && Boolean(focus.step || focus.line)
  const root = useRef<HTMLDivElement>(null)
  useEffect(
    function revealDeepLink() {
      if (deep) root.current?.scrollIntoView({ block: 'start' })
    },
    [deep],
  )
  const logs = logsServed(view.run.provider)
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const running = useRunningCount(run, job.id)
  const shown = logs || pane !== 'logs' ? pane : 'steps'
  const toggle = (
    <Segmented
      label="Job view"
      value={shown}
      options={[
        { value: 'steps', label: 'Steps' },
        ...(logs ? [{ value: 'logs' as const, label: 'Logs' }] : []),
        { value: 'tests', label: running > 0 ? `Tests ${running}` : 'Tests' },
      ]}
      onChange={onPane}
    />
  )
  const actions = (
    <>
      {toggle}
      {job.url ? <LinkButton href={job.url} icon="external" external label="Open job on GitHub" /> : null}
    </>
  )
  return (
    <div className="job-section" ref={root}>
      <div className="job-pane" key={shown}>
        {shown === 'steps' ? (
          <JobPanel view={view} job={job} drift={drift} mode={mode} toggle={toggle} />
        ) : shown === 'tests' ? (
          <Cell id="job-tests" span="full" size="l" title={`${job.name} tests`} actions={actions}>
            <LiveTests run={run} job={job.id} />
          </Cell>
        ) : (
          <Cell
            id="job-logs"
            span="full"
            size="flow"
            reason="The log viewer is the content of its tab and scrolls inside its own box, which is tied to the screen height."
            title={`${job.name} log`}
            meta={job.duration_s ? duration(job.duration_s) : undefined}
            actions={actions}
          >
            <JobLogs view={view} job={job} drift={drift} mode={mode} focus={deep ? focus : {}} link={LINK} />
          </Cell>
        )}
      </div>
    </div>
  )
}
