import { poll } from '../../api/api'
import { useLivePollMs } from '../../app/refresh'
import { useMemo } from 'react'
import type { LogFocus } from '../../app/route'
import { toProblem } from '../../lib/problem'
import type { JobView, RunView, Mode } from '../../model/types'
import { ErrorState, Skeleton } from '../../ui'
import { useDiagnosisQuery } from '../diagnosis/api'
import { useJobLogQuery } from './api'
import { LogView, type LogLink } from './LogView'
import { NotReady } from './NotReady'
import { parseLog } from './parse'
import { GuidedEmpty, routeAction } from '../onboarding/empty'

export const JobLogs = ({
  view,
  job,
  drift,
  mode,
  focus,
  link,
}: {
  view: RunView
  job: JobView
  drift: number
  mode: Mode
  focus: LogFocus
  link: LogLink
}) => {
  const runKey = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const running = job.status === 'in_progress'
  const waiting = job.status !== 'completed'
  const pollMs = useLivePollMs(5000)
  const { data, error, isLoading } = useJobLogQuery(
    { ...runKey, job: job.id },
    { ...poll(waiting && mode !== 'demo' ? pollMs : 0) },
  )
  const { data: diagnosis } = useDiagnosisQuery(runKey)
  const parsed = useMemo(() => (data ? parseLog(data.text) : null), [data])
  const annotations = useMemo(
    () => (diagnosis?.annotations ?? []).filter((a) => a.job_id === job.id),
    [diagnosis, job.id],
  )
  const failureLines = useMemo(
    () => (diagnosis?.failures ?? []).flatMap((f) => (f.job_id === job.id && f.log_line ? [f.log_line] : [])),
    [diagnosis, job.id],
  )

  if (isLoading) return <Skeleton lines={8} />
  if (error) {
    const problem = toProblem(error)
    if (problem.code === 'not_ready' || (waiting && problem.status === 404))
      return <NotReady view={view} job={job} drift={drift} mode={mode} />
    return <ErrorState error={error} />
  }
  if (!parsed) return <Skeleton lines={8} />
  if (parsed.lines.length === 0)
    return (
      <GuidedEmpty
        title="This log is empty"
        why="The job produced no output."
        action={routeAction({ name: 'run', ...runKey, tab: 'jobs' }, 'Open the jobs list')}
      />
    )
  return (
    <LogView
      parsed={parsed}
      steps={job.step_views ?? []}
      annotations={annotations}
      failureLines={failureLines}
      runKey={runKey}
      jobId={job.id}
      focus={focus}
      link={link}
      running={running}
    />
  )
}
