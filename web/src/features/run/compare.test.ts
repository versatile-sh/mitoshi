import { describe, expect, it } from 'vite-plus/test'
import type { StepView } from '../../model/types'
import { compareRuns, isClear, orderedJobs } from './compare'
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
  it('matches reordered jobs by name, with the change of their time and the attempt they passed in', () => {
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
    expect(result).toMatchObject({ wallA: 33, wallB: 22 })
    expect(result.jobs.map((row) => row.delta)).toEqual([-7, 5, 0])
    expect(result.jobs.map((row) => row.passedOnly)).toEqual(['b', 'a', null])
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
    const { jobs } = compareRuns(a, b, 0)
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

  it('moves the time of a job that still runs, and tells no change before it took longer', () => {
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
    const now = Date.parse(b.at)
    const result = compareRuns(a, b, now + 5000)
    expect(result.wallB).toBe(17)
    expect(result.jobs[0]).toMatchObject({ secondsA: 20, secondsB: 15, steps: [{ secondsB: 7 }] })
    expect([result.jobs[0]?.delta, result.jobs[0]?.steps[0]?.delta]).toEqual([undefined, undefined])
    expect(result.jobs[1]).toMatchObject({ queueB: 8, secondsB: undefined })
    expect(compareRuns(a, b, now + 15000).jobs[0]?.delta).toBe(5)
    expect(b.jobs?.[0]?.duration_s).toBe(10)
  })

  it('takes a skipped, cancelled or missing job for no job that passed only once', () => {
    const a = view([job({ conclusion: 'failure' }), job({ name: 'cancel' })], 'completed')
    const b = view(
      [
        job({ conclusion: 'skipped', duration_s: 0 }),
        job({ name: 'cancel', conclusion: 'cancelled', duration_s: 1 }),
      ],
      'completed',
    )
    const { jobs } = compareRuns(a, b, 0)
    expect(jobs.map((row) => row.passedOnly)).toEqual([null, null])
    expect(jobs[0]?.delta).toBeUndefined()
    expect(compareRuns(a, { ...b, jobs: null }, 0).jobs.map((row) => row.delta)).toEqual([
      undefined,
      undefined,
    ])
  })
})

describe('compareRuns of an attempt that ran only the failed jobs again', () => {
  const FIRST = '2026-12-22T02:08:59Z'
  const AGAIN = '2026-12-22T02:12:53Z'
  const a = view(
    [
      job({ name: 'build', started_at: FIRST, queue_s: 9 }),
      job({ name: 'race', group: 'race', conclusion: 'failure', started_at: FIRST }),
      job({ name: 'all checks', conclusion: 'failure', needs: ['build', 'race'], started_at: FIRST }),
      job({ name: 'deploy', conclusion: 'skipped', duration_s: 0 }),
    ],
    'completed',
  )
  const b = view(
    [
      job({ name: 'build', kept: true, started_at: FIRST, queue_s: 0, step_views: [step('make', 1, 5)] }),
      job({ name: 'race', group: 'race', conclusion: 'success', started_at: AGAIN, duration_s: 14 }),
      job({ name: 'all checks', conclusion: 'success', started_at: AGAIN }),
      job({ name: 'deploy', started_at: AGAIN }),
    ],
    'completed',
  )
  a.run.started_at = '2026-12-22T02:08:02Z'
  b.run.attempt = 2
  b.run.started_at = '2026-12-22T02:12:44Z'
  const result = compareRuns(a, b, 0)
  const build = result.jobs.find((j) => j.name === 'build')

  it('compares nothing of a job that did not run again: no time, no wait, no steps', () => {
    expect(build).toMatchObject({ keptA: false, keptB: true, secondsA: 10, queueA: 9, steps: [] })
    expect([build?.secondsB, build?.queueB, build?.delta]).toEqual([undefined, undefined, undefined])
  })

  it('knows no wait of a job that was skipped', () => {
    const deploy = result.jobs.find((j) => j.name === 'deploy')
    expect([deploy?.queueA, deploy?.queueB]).toEqual([undefined, 0])
  })

  it('counts what each attempt ran and what it took over', () => {
    expect(result).toMatchObject({ ranA: 3, keptA: 0, ranB: 3, keptB: 1 })
  })

  it('calls the job flaky that decided, and not the one that failed because of it', () => {
    const turned = result.jobs.filter((j) => j.passedOnly === 'b')
    expect(turned.map((j) => [j.name, j.flaky])).toEqual([
      ['race', true],
      ['all checks', false],
    ])
  })

  it('puts the flaky job first, then the one that turned with it, and the jobs that did not run again last', () => {
    expect(orderedJobs(result.jobs, 'change').map((j) => j.name)).toEqual([
      'race',
      'all checks',
      'deploy',
      'build',
    ])
  })
})

describe('isClear', () => {
  it('takes a change under 5 seconds or a tenth of the duration for noise', () => {
    expect(isClear({ secondsA: 10, delta: 4 })).toBe(false)
    expect(isClear({ secondsA: 600, delta: -40 })).toBe(false)
    expect(isClear({ secondsA: 600, delta: -90 })).toBe(true)
    expect(isClear({ secondsA: 10, delta: undefined })).toBe(false)
  })
})

describe('orderedJobs', () => {
  const a = view([
    job({ name: 'old' }),
    job({ name: 'build' }),
    job({ name: 'test' }),
    job({ name: 'lint', conclusion: 'failure' }),
  ])
  const b = view([
    job({ name: 'build', duration_s: 12 }),
    job({ name: 'test', duration_s: 6 }),
    job({ name: 'lint', conclusion: 'success' }),
  ])

  it('puts another result first, then the longest change, and a job of one attempt last', () => {
    expect(orderedJobs(compareRuns(a, b, 0).jobs, 'change').map((j) => j.name)).toEqual([
      'lint',
      'test',
      'build',
      'old',
    ])
  })

  it('keeps the order of the run when that is asked for', () => {
    expect(orderedJobs(compareRuns(a, b, 0).jobs, 'run').map((j) => j.name)).toEqual([
      'old',
      'build',
      'test',
      'lint',
    ])
  })
})
