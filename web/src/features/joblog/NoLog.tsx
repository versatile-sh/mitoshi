import { useConfig } from '../../app/config'
import { toProblem } from '../../lib/problem'
import type { JobView } from '../../model/types'
import { Button, Empty, ErrorState } from '../../ui'
import { neverRan } from './api'

type Words = { title: string; text: string }

const wordsFor = (job: JobView, detail: string): Words => {
  if (job.conclusion === 'skipped')
    return { title: 'This job was skipped', text: 'It ran no step, so it has no log.' }
  if (neverRan(job))
    return { title: 'This job never started', text: 'It ended before a runner took it, so it has no log.' }
  if (job.conclusion === 'cancelled')
    return {
      title: 'This job left no log',
      text: detail || 'It was cancelled before GitHub could store one.',
    }
  if (job.status === 'completed')
    return {
      title: 'The log of this job is gone',
      text: detail || 'GitHub deletes the logs of a run after some time.',
    }
  if (job.status === 'in_progress')
    return {
      title: 'The log comes when the job ends',
      text: 'GitHub hands out the log of a job after its last step. It appears here by itself.',
    }
  return { title: 'This job has not started', text: 'Its log appears here after it ran.' }
}

export type NoLogProps = {
  job: JobView
  error: unknown
  onRetry?: (() => void) | undefined
  onSteps?: (() => void) | undefined
}

/** Why the place of a log is empty, in the words of the job: it waits, never ran, or its log is gone; any other error is shown as one. */
export const NoLog = ({ job, error, onRetry, onSteps }: NoLogProps) => {
  const { mode } = useConfig()
  const { code, status, detail } = toProblem(error)
  const expected = !error || code === 'not_ready' || status === 404 || status === 410
  if (!expected) return <ErrorState error={error} {...(onRetry ? { onRetry } : {})} />
  const { title, text } = wordsFor(job, mode === 'demo' ? detail : '')
  return (
    <Empty title={title}>
      <p>{text}</p>
      {onSteps && !neverRan(job) ? (
        <Button variant="ghost" className="log-to-steps" onClick={onSteps}>
          See the steps
        </Button>
      ) : null}
    </Empty>
  )
}
