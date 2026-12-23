import type { Finding, JobView, Saturation } from '../../model/types'
import { jobDuration, queueOf, type Lane } from './derive'
import { jobMetrics, type Metrics } from './metrics'

export type JobFacts = Metrics & { duration_s: number; queue_s: number }

/** The numbers the job detail shows: duration and waiting time with the sampled resource use. */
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

const inBrackets = (name: string): string => /\((.*)\)$/.exec(name)?.[1] ?? name

/** What a job of a group is called under the name of its group: its place among the parts of a split job, else the values it ran with. */
export const nameInLane = ({ label, ratio, jobs }: Lane, at: number): string => {
  if (ratio !== undefined) return `part ${at + 1}`
  const values = inBrackets(jobs[at]?.name ?? '')
  const said = `${inBrackets(label)}, `
  return values.startsWith(said) ? values.slice(said.length) : values
}

/** The findings that point at a job: by id, by its name or its number in its group as target, or by the job name in the untrusted block. */
export const findingsOfJob = (all: readonly Finding[], job: JobView): Finding[] => {
  const names = [job.name, ...(job.group ? [`${job.group} · shard ${job.index ?? 0}`] : [])]
  return all.filter(
    (f) =>
      f.job_id === job.id ||
      names.some((n) => named(f.target, n)) ||
      (f.untrusted?.['job'] !== undefined && f.untrusted['job'] === job.name),
  )
}
