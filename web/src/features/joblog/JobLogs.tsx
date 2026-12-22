import { useMemo } from 'react'
import type { LogFocus } from '../../app/route'
import type { JobView, RunView, StepView } from '../../model/types'
import { Empty, Skeleton } from '../../ui'
import { useDiagnosisQuery } from '../diagnosis/api'
import type { Annotation } from '../diagnosis/types'
import { formatCount } from '../logs/derive'
import { neverRan, useJobLog } from './api'
import { LogView, type LogLink } from './LogView'
import { NoLog } from './NoLog'
import { parseLog } from './parse'

const NO_STEPS: StepView[] = []

const cutNote = (job: number, skipped: number): Annotation[] =>
  skipped === 0
    ? []
    : [
        {
          job_id: job,
          level: 'notice',
          message: `This log is very long: only its end is here, from line ${formatCount(skipped + 1)} on.`,
        },
      ]

export type JobLogsProps = {
  view: RunView
  job: JobView
  focus: LogFocus
  link: LogLink
  onSteps?: () => void
}

/** The whole log of a job by step, or why there is none yet. */
export const JobLogs = ({ view, job, focus, link, onSteps }: JobLogsProps) => {
  const runKey = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const { data, error, refetch } = useJobLog(runKey, job)
  const { data: diagnosis } = useDiagnosisQuery(runKey)
  const steps = job.step_views ?? NO_STEPS
  const parsed = useMemo(() => (data ? parseLog(data.text, steps, data.skipped) : null), [data, steps])
  const annotations = useMemo(
    () => [
      ...cutNote(job.id, data?.skipped ?? 0),
      ...(diagnosis?.annotations ?? []).filter((a) => a.job_id === job.id),
    ],
    [diagnosis, job.id, data?.skipped],
  )
  const failureLines = useMemo(
    () => (diagnosis?.failures ?? []).flatMap((f) => (f.job_id === job.id && f.log_line ? [f.log_line] : [])),
    [diagnosis, job.id],
  )

  if (!parsed)
    return error || neverRan(job) ? (
      <NoLog job={job} error={error} onRetry={() => void refetch()} onSteps={onSteps} />
    ) : (
      <Skeleton lines={8} />
    )
  if (parsed.lines.length === 0) return <Empty title="The log is empty">This job wrote no output.</Empty>
  return (
    <LogView
      parsed={parsed}
      annotations={annotations}
      failureLines={failureLines}
      runKey={runKey}
      jobId={job.id}
      focus={focus}
      link={link}
      running={job.status === 'in_progress'}
    />
  )
}
