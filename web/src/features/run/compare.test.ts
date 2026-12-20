import { describe, expect, it } from 'vite-plus/test'
import type { StepView } from '../../model/types'
import { compareRuns, orderedJobs } from './compare'
import { job, view } from './testViews'

const step = (name: string, number: number, duration_s: number, over: Partial<StepView> = {}): StepView => ({
  name,
  number,
  duration_s,
  status: 'completed',
  conclusion: 'success',
  pct_of_job: 0,
  kind: 'test',
  ...over,
})

describe('compareRuns', () => {
  it('matches reordered jobs by name and counts signed time and outcome changes independently', () => {
    const a = view(
      [
        job({ id: 1, name: 'test', conclusion: 'timed_out', queue_s: 8 }),
        job({ id: 2, name: 'lint', conclusion: 'success' }),
        job({ id: 3, name: 'build', conclusion: 'failure' }),
      ],
      'completed',
    )
    const b = view(
      [
        job({ id: 4, name: 'lint', conclusion: 'failure', duration_s: 15 }),
        job({ id: 5, name: 'build', conclusion: 'failure' }),
        job({ id: 6, name: 'test', conclusion: 'success', duration_s: 3, queue_s: 4 }),
      ],
      'completed',
    )
    a.analysis.totals.wall_s = 33
    b.elapsed_s = 22
    const result = compareRuns(a, b, 0)
    expect(result).toMatchObject({ wallA: 33, wallB: 22, faster: 1, slower: 1, fixed: 1, broken: 1 })
    expect(result.jobs.map((row) => row.delta)).toEqual([-7, 5, 0])
    expect(result.jobs[0]).toMatchObject({ queueA: 8, queueB: 4, a: { id: 1 }, b: { id: 6 } })
  })

  it('pairs repeated job and step names by occurrence and retains one-sided rows', () => {
    const a = view(
      [
        job({ id: 1, step_views: [step('test', 1, 5, { conclusion: 'failure' }), step('test', 2, 4)] }),
        job({ id: 2, step_views: null }),
        job({ id: 3, name: 'old' }),
      ],
      'completed',
    )
    const b = view(
      [
        job({ id: 4, step_views: [step('setup', 1, 1), step('test', 2, 2), step('test', 3, 6)] }),
        job({ id: 5, duration_s: 0 }),
        job({ id: 6, name: 'new', step_views: [step('publish', 1, 1)] }),
      ],
      'completed',
    )
    const { jobs, faster } = compareRuns(a, b, 0)
    expect(faster).toBe(1)
    expect(new Set(jobs.map((row) => row.key)).size).toBe(4)
    expect(jobs.map((row) => [row.a?.id, row.b?.id, row.delta])).toEqual([
      [1, 4, 0],
      [2, 5, -10],
      [3, undefined, undefined],
      [undefined, 6, undefined],
    ])
    expect(jobs[0]?.steps.map((row) => row.delta)).toEqual([-3, 2, undefined])
    expect(jobs[0]?.steps[0]).toMatchObject({ a: { conclusion: 'failure' }, b: { conclusion: 'success' } })
    expect(jobs[3]?.steps[0]).toMatchObject({ name: 'publish', secondsA: undefined, secondsB: 1 })
  })

  it('advances live wall, queue, job and step times without counting provisional speedups', () => {
    const a = view([job({ duration_s: 20, step_views: [step('test', 1, 10)] })], 'completed')
    const b = view([
      job({
        status: 'in_progress',
        started_at: a.at,
        step_views: [step('test', 1, 2, { status: 'in_progress', conclusion: '' })],
      }),
      job({ name: 'deploy', status: 'queued', queue_s: 3 }),
    ])
    b.elapsed_s = 12
    const now = Date.parse(b.at) + 5000
    const result = compareRuns(a, b, now)
    expect(result).toMatchObject({ wallB: 17, faster: 0, slower: 0 })
    expect(result.jobs[0]).toMatchObject({ secondsA: 20, secondsB: 15, delta: -5, steps: [{ delta: -3 }] })
    expect(result.jobs[1]).toMatchObject({ queueB: 8, secondsB: undefined })
    expect(compareRuns(b, a, now + 10000)).toMatchObject({ wallA: 27, faster: 0, slower: 0 })
    expect(b.jobs?.[0]?.duration_s).toBe(10)
  })

  it('does not count a skipped, cancelled or missing job as a fix or speedup', () => {
    const a = view([job({ conclusion: 'failure' }), job({ name: 'cancel' })], 'completed')
    const b = view(
      [
        job({ conclusion: 'skipped', duration_s: 0 }),
        job({ name: 'cancel', conclusion: 'cancelled', duration_s: 1 }),
      ],
      'completed',
    )
    expect(compareRuns(a, b, 0)).toMatchObject({ faster: 0, fixed: 0, broken: 0 })
    expect(compareRuns(a, b, 0).jobs[0]?.delta).toBeUndefined()
    expect(compareRuns(a, { ...b, jobs: null }, 0).jobs.map((row) => row.delta)).toEqual([
      undefined,
      undefined,
    ])
  })
})

describe('orderedJobs', () => {
  it('leaves unmatched jobs last and preserves run order after sorting', () => {
    const a = view([job({ name: 'old' }), job({ name: 'build' }), job({ name: 'test' })])
    const b = view([job({ name: 'build', duration_s: 12 }), job({ name: 'test', duration_s: 6 })])
    const { jobs } = compareRuns(a, b, 0)
    expect(orderedJobs(jobs, 'faster').map((j) => j.delta)).toEqual([-4, 2, undefined])
    expect(orderedJobs(jobs, 'slower').map((j) => j.delta)).toEqual([2, -4, undefined])
    expect(orderedJobs(jobs, 'run').map((j) => j.name)).toEqual(['old', 'build', 'test'])
  })
})
