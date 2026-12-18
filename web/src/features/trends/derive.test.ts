import { describe, expect, it } from 'vite-plus/test'
import type { Conclusion, RunSummary, Status } from '../../model/types'
import { failureByDay, trendRepos } from './derive'

const run = (created_at: string, conclusion: Conclusion, status: Status = 'completed'): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status,
  conclusion,
  created_at,
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

describe('failureByDay', () => {
  it('is empty without finished runs', () => {
    expect(failureByDay([])).toEqual([])
    expect(failureByDay([run('2026-12-18T10:00:00Z', '', 'in_progress')])).toEqual([])
  })

  it('rates failed over finished per UTC day and keeps empty days', () => {
    const days = failureByDay([
      run('2026-12-16T22:00:00Z', 'success'),
      run('2026-12-18T01:00:00Z', 'failure'),
      run('2026-12-18T09:00:00Z', 'timed_out'),
      run('2026-12-18T12:00:00Z', 'success'),
      run('2026-12-18T13:00:00Z', 'cancelled'),
    ])
    expect(days.map((d) => d.day)).toEqual(['2026-12-16', '2026-12-17', '2026-12-18'])
    expect(days.map((d) => d.finished)).toEqual([1, 0, 3])
    expect(days.map((d) => d.failed)).toEqual([0, 0, 2])
    expect(days[0]?.rate).toBe(0)
    expect(days[1]?.rate).toBeNull()
    expect(days[2]?.rate).toBeCloseTo(66.67, 1)
  })
})

describe('trendRepos', () => {
  it.each([
    [['a'], ['x', 'y'], 3, ['a']],
    [[], ['x', 'y', 'z', 'w'], 3, ['x', 'y', 'z']],
    [[], [], 3, []],
    [['a', 'b', 'c', 'd'], ['x'], 2, ['a', 'b']],
  ])('picks %j over %j with limit %i', (picked, followed, limit, want) => {
    expect(trendRepos(picked, followed, limit)).toEqual(want)
  })
})
