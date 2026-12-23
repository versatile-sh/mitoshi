import { describe, expect, it } from 'vite-plus/test'
import type { Failure } from '../diagnosis/types'
import { causesOf } from './causes'
import type { JobNode } from './derive'

const job = (jobId: number): JobNode => ({
  key: `check:${jobId}`,
  jobId,
  name: `job ${jobId}`,
  status: 'completed',
  conclusion: 'failure',
  duration_s: 5,
  required: false,
  url: null,
})

const failure = (over: Partial<Failure>): Failure => ({
  id: String(over.job_id),
  job_id: 0,
  kind: 'gate',
  title: 'the build failed',
  message: '',
  excerpt: ['exit code 1'],
  hint: '',
  ...over,
})

const jobsOfEach = (failures: Failure[]) =>
  causesOf([job(1), job(2), job(3)], failures).map((c) => [c.jobs.map((j) => j.jobId), c.failure?.title])

describe('causesOf', () => {
  it('puts the jobs with the same cause together, so that it is told once', () => {
    expect(
      jobsOfEach([failure({ job_id: 1 }), failure({ job_id: 2, title: 'a test' }), failure({ job_id: 3 })]),
    ).toEqual([
      [[1, 3], 'the build failed'],
      [[2], 'a test'],
    ])
  })

  it('finds the jobs of a failure that names several of them', () => {
    expect(jobsOfEach([failure({ job_id: 1, job_ids: [1, 2, 3] })])).toEqual([
      [[1, 2, 3], 'the build failed'],
    ])
  })

  it('keeps a job without a diagnosis by itself, in its place', () => {
    expect(jobsOfEach([failure({ job_id: 2 })])).toEqual([
      [[1], undefined],
      [[2], 'the build failed'],
      [[3], undefined],
    ])
  })
})
