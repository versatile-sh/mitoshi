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

/** Whether the sampler measured CPU or memory for the job; a job without either has nothing to chart. */
export const hasSamples = (facts: Pick<JobFacts, 'cpu' | 'mem'>): boolean =>
  facts.cpu !== null || facts.mem !== null

export const satLabel: Record<Exclude<Saturation, ''>, string> = {
  cpu: 'cpu sat',
  memory: 'mem sat',
  io: 'io sat',
}

export const satHint: Record<Exclude<Saturation, ''>, string> = {
  cpu: 'CPU saturated: the run queue was longer than the cores',
  memory: 'Memory saturated: the runner was reclaiming or swapping',
  io: 'I/O saturated: processes waited on the disk',
}

const named = (target: string, name: string): boolean => target === name || target.startsWith(`${name} ·`)

/** The findings that point at a job: by id, by its name or shard label as target, or by the job name in the untrusted block. */
export const findingsOfJob = (all: readonly Finding[], job: JobView): Finding[] => {
  const names = [job.name, ...(job.group ? [`${job.group} · shard ${job.index ?? ''}`.trim()] : [])]
  return all.filter(
    (f) =>
      f.job_id === job.id ||
      names.some((n) => named(f.target, n)) ||
      (f.untrusted?.['job'] !== undefined && f.untrusted['job'] === job.name),
  )
}
