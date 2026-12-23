import { describe, expect, it } from 'vite-plus/test'
import { findingsOfJob, hasSamples, jobFacts, shardLabel } from './jobFacts'
import { finding, job } from './testViews'

describe('jobFacts', () => {
  it('reports wall and queue time, with the running job on the clock', () => {
    const j = job({ status: 'in_progress', duration_s: 20, queue_s: 5, started_at: '2026-12-18T00:00:05Z' })
    expect(jobFacts(j, 3)).toMatchObject({ duration_s: 23, queue_s: 5, sampled: false })
  })

  it('counts a job still waiting for a runner as queued until it starts', () => {
    const j = job({ status: 'queued', duration_s: 0, queue_s: 7, started_at: null })
    expect(jobFacts(j, 4).queue_s).toBe(11)
  })
})

describe('findingsOfJob', () => {
  const j = job({ id: 7, name: 'portability (macos)', group: 'portability', index: 2 })

  it('matches by job id, by job name and by shard label', () => {
    const all = [
      finding({ id: 'a', job_id: 7, target: 'other' }),
      finding({ id: 'b', target: 'portability (macos)' }),
      finding({ id: 'c', target: 'portability · shard 2' }),
      finding({ id: 'd', target: 'portability · shard 3' }),
      finding({ id: 'e', target: 'unrelated' }),
    ]
    expect(findingsOfJob(all, j).map((f) => f.id)).toEqual(['a', 'b', 'c'])
  })

  it('gives the first shard its number, which the server leaves out', () => {
    const first = job({ id: 8, name: 'portability (0)', group: 'portability' })
    expect(shardLabel(first)).toBe('shard 0')
    expect(findingsOfJob([finding({ target: 'portability · shard 0' })], first)).toHaveLength(1)
  })

  it('matches the job name carried in the untrusted block', () => {
    const f = finding({ id: 'u', target: 'x', untrusted: { job: 'portability (macos)' } })
    expect(findingsOfJob([f], j)).toHaveLength(1)
  })

  it('does not match a longer job name that shares the prefix', () => {
    expect(findingsOfJob([finding({ target: 'portability (macos) extra' })], j)).toHaveLength(0)
  })
})

describe('hasSamples', () => {
  it('is false for a job the sampler did not measure', () => {
    expect(hasSamples(jobFacts(job({}), 0))).toBe(false)
  })

  it('is true when either CPU or memory was measured', () => {
    expect(hasSamples({ cpu: 12, mem: null })).toBe(true)
    expect(hasSamples({ cpu: null, mem: 30 })).toBe(true)
  })
})
