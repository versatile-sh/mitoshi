import { useEffect, useRef, useState } from 'react'
import type { LogFocus } from '../../app/route'
import type { JobView, RunView } from '../../model/types'
import { Cell, LinkButton, Segmented } from '../../ui'
import { duration } from '../../lib/format'
import { JobPanel } from '../run/JobPanel'
import { JobLogs } from './JobLogs'
import './logs.css'

type Tab = 'steps' | 'logs'

export const JobSection = ({
  view,
  job,
  drift,
  mode,
  focus,
}: {
  view: RunView
  job: JobView
  drift: number
  mode: string
  focus: LogFocus
}) => {
  const deep = focus.job === job.id && Boolean(focus.step || focus.line)
  const [tab, setTab] = useState<Tab>(deep ? 'logs' : 'steps')
  const root = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (deep) root.current?.scrollIntoView({ block: 'start' })
  }, [deep])
  return (
    <div className="job-section" ref={root}>
      <Segmented
        label="Job view"
        value={tab}
        options={[
          { value: 'steps', label: 'Steps' },
          { value: 'logs', label: 'Logs' },
        ]}
        onChange={setTab}
      />
      {tab === 'steps' ? (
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
          <JobLogs view={view} job={job} drift={drift} mode={mode} focus={deep ? focus : {}} />
        </Cell>
      )}
    </div>
  )
}
