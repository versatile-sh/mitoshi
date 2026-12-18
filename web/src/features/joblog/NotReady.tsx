import { poll, useSamplesQuery } from '../../api/api'
import { duration } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { Empty, StatusIcon } from '../../ui'
import { stepDuration } from '../run/derive'
import { Footprint } from '../run/Footprint'

export const NotReady = ({
  view,
  job,
  drift,
  mode,
}: {
  view: RunView
  job: JobView
  drift: number
  mode: string
}) => {
  const { currentData: samples } = useSamplesQuery(
    { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt, job: job.id },
    { skip: !view.has_samples, ...poll(job.status === 'in_progress' && mode !== 'demo' ? 5000 : 0) },
  )
  const steps = job.step_views ?? []
  const started = job.status === 'in_progress'
  return (
    <div className="log-wait">
      <Empty title={started ? 'Logs are available when the step finishes' : 'This job has not started yet'}>
        {started
          ? 'GitHub serves a job log after the job completes. This page checks again by itself; meanwhile, here is what the job is doing.'
          : 'The log appears here once the job runs.'}
      </Empty>
      {steps.length ? (
        <ol className="log-wait-steps" aria-label="Live step status">
          {steps.map((s) => (
            <li key={s.number} className={s.status === 'in_progress' ? 'is-running' : undefined}>
              <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
              <span className="log-wait-name">{s.name}</span>
              <span className="mono muted">
                {s.status === 'pending' ? '–' : duration(stepDuration(s, drift))}
              </span>
            </li>
          ))}
        </ol>
      ) : null}
      <Footprint samples={samples ?? []} steps={steps} hasSampler={view.has_samples} />
    </div>
  )
}
