import { useMemo } from 'react'
import type { LogFocus } from '../../app/route'
import type { JobView, RunView, StepView } from '../../model/types'
import { Empty, Skeleton } from '../../ui'
import type { Annotation } from '../diagnosis/types'
import { neverRan, useJobLog } from './api'
import { LogView } from './LogView'
import { NoLog } from './NoLog'
import { onlyStep, parseLog } from './parse'

const LINK = { tab: 'jobs', pane: 'logs' } as const
const NO_NOTES: Annotation[] = []
const NO_LINES: number[] = []
const NO_STEPS: StepView[] = []

const whyEmpty = (step: StepView): { title: string; children: string } => {
  if (step.conclusion === 'skipped') return { title: 'This step was skipped', children: 'It wrote no log.' }
  if (step.status === 'pending')
    return { title: 'This step has not started', children: 'Its log appears here.' }
  return { title: 'No output', children: 'This step wrote nothing to the log.' }
}

export type StepLogProps = {
  view: RunView
  job: JobView
  step: StepView
  line?: number | undefined
}

/** What one step wrote, in the place where the step was picked: the same viewer as the whole log, cut to its lines. It opens at `line`, else at the first failure. */
export const StepLog = ({ view, job, step, line }: StepLogProps) => {
  const runKey = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const { data, error, refetch } = useJobLog(runKey, job)
  const steps = job.step_views ?? NO_STEPS
  const parsed = useMemo(() => (data ? parseLog(data.text, steps, data.skipped) : null), [data, steps])
  const part = useMemo(() => (parsed ? onlyStep(parsed, step.number) : null), [parsed, step.number])
  const focus: LogFocus = useMemo(() => (line ? { line } : {}), [line])

  if (step.conclusion === 'skipped') return <Empty {...whyEmpty(step)} />
  if (!part)
    return error || neverRan(job) ? (
      <NoLog job={job} error={error} onRetry={() => void refetch()} />
    ) : (
      <Skeleton lines={8} />
    )
  if (part.lines.length === 0) return <Empty {...whyEmpty(step)} />
  return (
    <LogView
      parsed={part}
      annotations={NO_NOTES}
      failureLines={NO_LINES}
      runKey={runKey}
      jobId={job.id}
      focus={focus}
      link={LINK}
      running={job.status === 'in_progress' && step.status === 'in_progress'}
      compact
    />
  )
}
