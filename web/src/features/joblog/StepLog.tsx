import { useMemo } from 'react'
import { poll } from '../../api/api'
import { useConfig } from '../../app/config'
import { useLivePollMs } from '../../app/refresh'
import { toProblem } from '../../lib/problem'
import type { JobView, RunView, StepView } from '../../model/types'
import { Empty, ErrorState, Skeleton } from '../../ui'
import { useJobLogQuery } from './api'
import { LogView } from './LogView'
import { parseLog } from './parse'
import { cutLog, stepRanges } from './stepLines'

const LINK = { tab: 'jobs', pane: 'logs' } as const
const NO_FOCUS = {}

const why = (step: StepView): { title: string; children: string } =>
  step.conclusion === 'skipped'
    ? { title: 'This step was skipped', children: 'It wrote no log.' }
    : { title: 'No output', children: 'The log has no lines for this step.' }

/** What one step wrote, in the place where the step was picked: the same viewer as the whole log, cut to its lines. */
export const StepLog = ({ view, job, step }: { view: RunView; job: JobView; step: StepView }) => {
  const { mode } = useConfig()
  const waiting = job.status !== 'completed'
  const pollMs = useLivePollMs(5000)
  const runKey = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const { data, error, isLoading } = useJobLogQuery(
    { ...runKey, job: job.id },
    { ...poll(waiting && mode !== 'demo' ? pollMs : 0) },
  )
  const steps = job.step_views
  const part = useMemo(() => {
    if (!data) return null
    const range = stepRanges(data.text, steps ?? []).get(step.number)
    return range ? cutLog(parseLog(data.text), range) : { lines: [], sections: [] }
  }, [data, steps, step.number])

  if (isLoading) return <Skeleton lines={8} />
  if (error) {
    const { code, status } = toProblem(error)
    return code === 'not_ready' || (waiting && status === 404) ? (
      <Empty title="The log comes when the job ends">
        GitHub hands out the log of a job after its last step. It appears here by itself.
      </Empty>
    ) : (
      <ErrorState error={error} />
    )
  }
  if (!part) return <Skeleton lines={8} />
  if (part.lines.length === 0) return <Empty {...why(step)} />
  return (
    <LogView
      parsed={part}
      steps={[]}
      annotations={[]}
      failureLines={[]}
      runKey={runKey}
      jobId={job.id}
      focus={NO_FOCUS}
      link={LINK}
      running={false}
      compact
    />
  )
}
