import { describe, expect, it } from 'vite-plus/test'
import { findingsOfJob, hasSamples, jobFacts, nameInLane, runnerOf } from './jobFacts'
import { finding, job } from './testViews'

describe('jobFacts', () => {
  it('reports duration and waiting time, with the running job on the clock', () => {
    const j = job({ status: 'in_progress', duration_s: 20, queue_s: 5, started_at: '2026-12-18T00:00:05Z' })
    expect(jobFacts(j, 3)).toMatchObject({ duration_s: 23, queue_s: 5, sampled: false })
  })

  it('counts a job still waiting for a runner as queued until it starts', () => {
    const j = job({ status: 'queued', duration_s: 0, queue_s: 7, started_at: null })
    expect(jobFacts(j, 4).queue_s).toBe(11)
  })
})

describe('runnerOf', () => {
  it('names the runner as the workflow does, and keeps the machine beside it', () => {
    expect(runnerOf({ labels: ['ubuntu-latest'], runner_name: 'GitHub Actions 1000046125' })).toEqual({
      label: 'ubuntu-latest',
      machine: 'GitHub Actions 1000046125',
    })
    expect(runnerOf({ labels: ['self-hosted', 'linux', 'gpu'] })).toEqual({
      label: 'self-hosted, linux, gpu',
      machine: '',
    })
  })
  it('falls back to the machine, then to the system, and never says one name twice', () => {
    expect(runnerOf({ labels: [], runner_name: 'mac-7' })).toEqual({ label: 'mac-7', machine: '' })
    expect(runnerOf({ os: 'linux' })).toEqual({ label: 'linux', machine: '' })
    expect(runnerOf({})).toEqual({ label: '', machine: '' })
  })
})

const lane = (label: string, names: string[], ratio?: number) => ({
  key: label,
  label,
  jobs: names.map((name, i) => job({ id: i + 1, name, group: label })),
  ...(ratio === undefined ? {} : { ratio }),
})

describe('nameInLane', () => {
  it('counts the parts of a split job from 1', () => {
    const parts = lane('e2e', ['e2e (0)', 'e2e (1)'], 1.2)
    expect([0, 1].map((at) => nameInLane(parts, at))).toEqual(['part 1', 'part 2'])
  })

  it('names a job that ran with other settings by them, without what its group says already', () => {
    expect(nameInLane(lane('test', ['test (18)', 'test (20)']), 1)).toBe('20')
    expect(nameInLane(lane('test (linux)', ['test (linux, arm64, 20)']), 0)).toBe('arm64, 20')
    expect(nameInLane(lane('build', ['build everything']), 0)).toBe('build everything')
  })
})

describe('findingsOfJob', () => {
  const j = job({ id: 7, name: 'portability (macos)', group: 'portability', index: 2 })

  it('matches by job id, by job name and by the number of the job in its group', () => {
    const all = [
      finding({ id: 'a', job_id: 7, target: 'other' }),
      finding({ id: 'b', target: 'portability (macos)' }),
      finding({ id: 'c', target: 'portability · shard 2' }),
      finding({ id: 'd', target: 'portability · shard 3' }),
      finding({ id: 'e', target: 'unrelated' }),
    ]
    expect(findingsOfJob(all, j).map((f) => f.id)).toEqual(['a', 'b', 'c'])
  })

  it('knows the first job of a group, whose number the server leaves out', () => {
    const first = job({ id: 8, name: 'portability (0)', group: 'portability' })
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
