import { useEffect, useRef } from 'react'
import type { JobPane, LogFocus } from '../../app/route'
import type { JobView, RunView, Mode } from '../../model/types'
import { Cell, LinkButton, Segmented } from '../../ui'
import { duration } from '../../lib/format'
import { JobPanel } from '../run/JobPanel'
import { JobLogs } from './JobLogs'
import './logs.css'

const LINK = { tab: 'jobs', pane: 'logs' } as const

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
  return (
    <div className="job-section" ref={root}>
      <Segmented
        label="Job view"
        value={pane}
        options={[
          { value: 'steps', label: 'Steps' },
          { value: 'logs', label: 'Logs' },
        ]}
        onChange={onPane}
      />
      {pane === 'steps' ? (
        <JobPanel view={view} job={job} drift={drift} mode={mode} />
      ) : (
        <Cell
          id="job-logs"
          span="full"
          title={`${job.name} log`}
          meta={job.duration_s ? duration(job.duration_s) : undefined}
          actions={
            job.url ? (
              <LinkButton href={job.url} icon="external" external label="Open job on GitHub" />
            ) : undefined
          }
        >
          <JobLogs view={view} job={job} drift={drift} mode={mode} focus={deep ? focus : {}} link={LINK} />
        </Cell>
      )}
    </div>
  )
}
