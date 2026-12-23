import { describe, expect, it } from 'vite-plus/test'
import { duration } from '../../lib/format'
import type { Conclusion, RunView } from '../../model/types'
import { compareRuns, type RunDiff } from './compare'
import { compareWords } from './compareWords'
import { job, view } from './testViews'

const attempt = (n: number, wall: number, conclusion: Conclusion): RunView => {
  const v = view([job({ name: 'test', conclusion })], 'completed')
  v.run.attempt = n
  v.run.conclusion = conclusion
  v.elapsed_s = wall
  v.analysis.totals.wall_s = wall
  return v
}

const said = (a: RunView, b: RunView, over: Partial<RunDiff> = {}): string =>
  compareWords(a, b, { ...compareRuns(a, b, 0), ...over })
    .replaceAll('attempt\u00a0', 'attempt ')
    .replaceAll('Attempt\u00a0', 'Attempt ')

describe('compareWords', () => {
  it('says how both ended and how much longer or shorter the second one took', () => {
    expect(said(attempt(1, 324, 'success'), attempt(2, 86, 'success'))).toBe(
      `Both attempts passed. Attempt 2 took ${duration(86)}, ${duration(238)} less than attempt 1.`,
    )
    expect(said(attempt(1, 60, 'success'), attempt(2, 90, 'cancelled'))).toBe(
      `Attempt 1 passed, attempt 2 was cancelled. Attempt 2 took ${duration(90)}, 30s more than attempt 1.`,
    )
    expect(said(attempt(1, 60, 'cancelled'), attempt(2, 60, 'cancelled'))).toBe(
      `Both attempts were cancelled. Both took ${duration(60)}.`,
    )
  })

  it('says how much of the difference is waiting, as long as it is a part worth naming', () => {
    const [a, b] = [attempt(1, 324, 'success'), attempt(2, 86, 'success')]
    expect(said(a, b, { waitA: 195, waitB: 19 })).toContain(
      `Of that, ${duration(176)} is waiting for a machine.`,
    )
    expect(said(a, b, { waitA: 250, waitB: 19 })).toContain('Nearly all of that is waiting for a machine.')
    expect(said(a, b, { waitA: 40, waitB: 19 })).not.toContain('waiting')
    expect(said(a, b, { waitA: 19, waitB: 195 })).not.toContain('waiting')
  })

  it('names the job that passed only once, and says that the code did not decide it', () => {
    expect(said(attempt(1, 60, 'failure'), attempt(2, 60, 'success'))).toBe(
      `Attempt 1 failed, attempt 2 passed. Both took ${duration(60)}. Passed only in attempt 2: test. The code was the same both times, so something else decided (a flaky job).`,
    )
  })

  it('counts them when they are more than two', () => {
    const [a, b] = [attempt(1, 60, 'failure'), attempt(2, 60, 'success')]
    const names = ['unit', 'race', 'lint']
    a.jobs = names.map((name) => job({ name, conclusion: 'failure' }))
    b.jobs = names.map((name) => job({ name, conclusion: 'success' }))
    expect(said(a, b)).toContain('Passed only in attempt 2: 3 jobs. The code was the same both times')
    expect(said({ ...a, jobs: a.jobs.slice(1) }, b)).toContain('Passed only in attempt 2: race and lint.')
  })

  it('compares no time of an attempt that ran only a part again, and says how large the part was', () => {
    const [a, b] = [attempt(1, 263, 'failure'), attempt(2, 72, 'failure')]
    const part = { ranA: 26, keptA: 0, ranB: 2, keptB: 24, jobs: [] }
    expect(said(a, b, part)).toBe(
      `Both attempts failed. Attempt 1 took ${duration(263)}. Attempt 2 ran only 2 of the 26 jobs again, in ${duration(72)}.`,
    )
    const live = { ...b, run: { ...b.run, status: 'in_progress' as const, conclusion: '' as const } }
    expect(said(a, live, part)).toBe(
      `Attempt 1 took ${duration(263)}. Attempt 2 runs only 2 of the 26 jobs again, for ${duration(72)} so far.`,
    )
  })

  it('says of an attempt that still runs how long it has run so far', () => {
    const b = attempt(2, 90, '')
    b.run.status = 'in_progress'
    b.jobs = []
    expect(said(attempt(1, 60, 'success'), b)).toBe(
      `Attempt 2 still runs, for ${duration(90)} so far. Attempt 1 took ${duration(60)} in all.`,
    )
  })
})
