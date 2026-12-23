import { jobsOf } from '../diagnosis/derive'
import type { Failure } from '../diagnosis/types'
import type { JobNode } from './derive'

/** The failed jobs that the same thing broke, and what it was; `failure` is undefined while nobody knows it. */
export type Cause = { key: string; jobs: JobNode[]; failure: Failure | undefined }

/** Failed jobs by what broke them, in their order: the ones with the same cause stand together, so that it is told once. */
export const causesOf = (failed: readonly JobNode[], failures: readonly Failure[]): Cause[] => {
  const causes = new Map<string, Cause>()
  for (const job of failed) {
    const failure = failures.find((f) => job.jobId !== null && jobsOf(f).includes(job.jobId))
    const key = failure ? [failure.title, ...(failure.excerpt ?? [])].join('\n') : job.key
    const cause = causes.get(key)
    if (cause) cause.jobs.push(job)
    else causes.set(key, { key, jobs: [job], failure })
  }
  return [...causes.values()]
}
