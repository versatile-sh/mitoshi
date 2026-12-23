import { describe, expect, it } from 'vite-plus/test'
import { duration } from '../../lib/format'
import type { StepView } from '../../model/types'
import type { Attempt } from './attempts'
import { asItRan, earlierJobs, fromEarlier, listedLanes, notAgain, ranIn, tookThen } from './kept'
import { job, view } from './testViews'

const at = (minute: number): string => `2026-12-22T02:${String(minute).padStart(2, '0')}:00Z`

const attempt = (n: number, started_at: string): Attempt => ({
  attempt: n,
  status: 'completed',
  conclusion: 'failure',
  created_at: started_at,
  started_at,
  actor: '',
})

const attempts = [attempt(3, at(30)), attempt(2, at(20)), attempt(1, at(0))]

const step = (number: number, from: number, to: number): StepView => ({
  number,
  name: `step ${number}`,
  status: 'completed',
  conclusion: 'success',
  started_at: at(from),
  completed_at: at(to),
  duration_s: 0,
  pct_of_job: 0,
  kind: 'other',
})

const old = (id: number, name: string, from: number, to: number, group = '') =>
  job({ id, name, group, kept: true, started_at: at(from), completed_at: at(to), duration_s: 0 })

describe('a job that was not run again', () => {
  it('gets the time that it and its steps took in the attempt that ran them', () => {
    const shown = asItRan({ ...old(1, 'build', 1, 5), step_views: [step(1, 1, 2), step(2, 2, 5)] })
    expect(shown.duration_s).toBe(240)
    expect(shown.step_views?.map((s) => [s.duration_s, s.pct_of_job])).toEqual([
      [60, 25],
      [180, 75],
    ])
  })

  it('has no time when it never ran, and a job of this attempt stays as it is', () => {
    const skipped = job({ kept: true, conclusion: 'skipped', completed_at: at(3), duration_s: 0 })
    expect(asItRan(skipped).duration_s).toBe(0)
    const own = job({ duration_s: 7 })
    expect(asItRan(own)).toBe(own)
  })

  it('is from the first of two attempts, and of more from the last one that had begun when it ended', () => {
    const early = { completed_at: at(9) }
    const late = { completed_at: at(24) }
    expect(ranIn(early, 2, [])).toBe(1)
    expect([ranIn(early, 3, attempts), ranIn(late, 3, attempts)]).toEqual([1, 2])
    expect(ranIn(early, 3, [])).toBeNull()
    expect([fromEarlier(1), fromEarlier(null)]).toEqual(['attempt\u00a01', 'an earlier attempt'])
  })
})

describe('how long such a job took', () => {
  it('is said together with the attempt that ran it', () => {
    expect(tookThen({ ...old(1, 'build', 1, 1), completed_at: at(1).replace(':00Z', ':13Z') }, 2)).toBe(
      `${duration(13)} in ${fromEarlier(1)}`,
    )
    expect(tookThen(old(1, 'build', 1, 5), 3)).toBe(`${duration(240)} in an earlier attempt`)
  })

  it('is not said of one that never ran', () => {
    expect(tookThen(job({ kept: true, conclusion: 'skipped', completed_at: at(3) }), 2)).toBe('')
  })
})

describe('the jobs that were not run again', () => {
  const third = view(
    [
      old(1, 'build', 1, 5),
      old(2, 'race (1)', 21, 25, 'race'),
      old(3, 'race (2)', 1, 6, 'race'),
      old(4, 'race (3)', 1, 7, 'race'),
      job({ id: 5, name: 'race (4)', group: 'race', conclusion: 'success', started_at: at(31) }),
    ],
    'completed',
  )
  third.run.attempt = 3

  it('stand under the attempt that ran them, the newest first and those of one group together', () => {
    const shown = earlierJobs(third, attempts).map((e) => [e.from, e.count, e.lanes.map((l) => l.label)])
    expect(shown).toEqual([
      [2, 1, ['race']],
      [1, 3, ['build', 'race']],
    ])
  })

  it('open and close apart from the group of the same name that ran', () => {
    const keys = listedLanes(third, attempts).map((l) => l.key)
    expect(keys).toEqual(['race', 'kept:race', 'kept:job:1', 'kept:race'])
  })

  it('are counted in one sentence, and not mentioned when there are none', () => {
    expect([notAgain(24), notAgain(1), notAgain(0)]).toEqual([
      '24 jobs did not run again.',
      '1 job did not run again.',
      '',
    ])
    expect(earlierJobs(view([job({})]), attempts)).toEqual([])
  })
})
