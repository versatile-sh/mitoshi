import type { Finding, JobView, Saturation } from '../../model/types'
import { jobDuration, queueOf } from './derive'
import { jobMetrics, type Metrics } from './metrics'

export type JobFacts = Metrics & { duration_s: number; queue_s: number }

/** The numbers the job detail shows: wall and queue time with the sampled resource use. */
export const jobFacts = (job: JobView, drift: number): JobFacts => ({
  ...jobMetrics(job),
  duration_s: jobDuration(job, drift),
  queue_s: queueOf(job, drift),
})

/** The runner of a job as its workflow names it, such as `ubuntu-latest`, and the machine that took the job. */
export const runnerOf = (
  job: Pick<JobView, 'labels' | 'runner_name' | 'os'>,
): { label: string; machine: string } => {
  const machine = job.runner_name ?? ''
  const label = (job.labels ?? []).join(', ') || machine || (job.os ?? '')
  return { label, machine: machine === label ? '' : machine }
}

/** Whether the sampler measured CPU or memory for the job; a job without either has nothing to chart. */
export const hasSamples = (facts: Pick<JobFacts, 'cpu' | 'mem'>): boolean =>
  facts.cpu !== null || facts.mem !== null

export const satLabel: Record<Exclude<Saturation, ''>, string> = {
  cpu: 'CPU',
  memory: 'Memory',
  io: 'Disk',
}

export const satHint: Record<Exclude<Saturation, ''>, string> = {
  cpu: 'All cores were busy and work waited for them',
  memory: 'The memory of the runner was full, so it had to swap or free some',
  io: 'The work waited for the disk',
}

const named = (target: string, name: string): boolean => target === name || target.startsWith(`${name} ·`)

/** The number of a job in its group. The server leaves the number out when it is zero. */
export const shardLabel = (job: JobView): string => `shard ${job.index ?? 0}`

/** The findings that point at a job: by id, by its name or shard label as target, or by the job name in the untrusted block. */
export const findingsOfJob = (all: readonly Finding[], job: JobView): Finding[] => {
  const names = [job.name, ...(job.group ? [`${job.group} · ${shardLabel(job)}`] : [])]
  return all.filter(
    (f) =>
      f.job_id === job.id ||
      names.some((n) => named(f.target, n)) ||
      (f.untrusted?.['job'] !== undefined && f.untrusted['job'] === job.name),
  )
}
