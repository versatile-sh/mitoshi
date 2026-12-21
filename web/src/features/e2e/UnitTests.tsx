import type { RunKey } from '../../api/api'
import { Cell, Picker } from '../../ui'
import { LiveTests } from '../livetests/LiveTests'
import type { JobTests } from '../livetests/types'

export type JobName = { id: number; name: string }

/** The job whose unit tests are shown: the asked one, else the first with a failure, else the first. */
export const unitJob = (jobs: readonly JobTests[], asked: number | undefined): JobTests | undefined =>
  jobs.find((j) => j.job_id === asked) ?? jobs.find((j) => j.failed > 0) ?? jobs[0]

/** The unit tests the sampler or a test report gave for a run, one job at a time. */
export const UnitTests = ({
  run,
  jobs,
  names,
  asked,
  onJob,
}: {
  run: RunKey
  jobs: readonly JobTests[]
  names: readonly JobName[]
  asked: number | undefined
  onJob: (id: number) => void
}) => {
  const job = unitJob(jobs, asked)
  if (!job) return null
  const nameOf = (id: number): string => names.find((n) => n.id === id)?.name ?? `Job ${id}`
  return (
    <Cell
      id="run-unit-tests"
      size="fill"
      body="list"
      scroll
      title="Unit tests"
      info="Tests that a job reported while it ran: what finished, how long it took and the output of a failure."
      actions={
        jobs.length > 1 ? (
          <Picker
            label="Job"
            triggerClassName="chip-btn"
            trigger={
              <>
                <span className="chip-key">Job</span>
                <span className="chip-value">{nameOf(job.job_id)}</span>
              </>
            }
            options={jobs.map((j) => ({ value: String(j.job_id), text: nameOf(j.job_id) }))}
            value={String(job.job_id)}
            searchable
            onSelect={(v) => onJob(Number(v))}
          />
        ) : (
          <span className="muted">{nameOf(job.job_id)}</span>
        )
      }
    >
      <LiveTests run={run} job={job.job_id} />
    </Cell>
  )
}
