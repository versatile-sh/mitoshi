import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { activeFirst, countsOf, matchesSearch, matchesStatus, statusOptions } from './filter'

const run = (over: Partial<RunSummary>): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T00:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

describe('matchesStatus', () => {
  const runs = [
    run({ id: 1 }),
    run({ id: 2, status: 'in_progress', conclusion: '' }),
    run({ id: 3, conclusion: 'failure' }),
  ]
  it('keeps running runs', () => {
    expect(runs.filter((r) => matchesStatus(r, 'running')).map((r) => r.id)).toEqual([2])
  })
  it('keeps failures', () => {
    expect(runs.filter((r) => matchesStatus(r, 'failed')).map((r) => r.id)).toEqual([3])
  })
})

describe('matchesSearch', () => {
  const runs = [
    run({ id: 1, repo: 'o/shop', number: 318, sha: '9f3c2ab0c1', title: 'Fix cache' }),
    run({ id: 2, repo: 'o/api', number: 7, sha: '1a7e5d3000', branch: 'feat/x' }),
  ]
  const foundBy = (q: string): number[] => runs.filter((r) => matchesSearch(r, q)).map((r) => r.id)

  it('finds a run by its title and its branch', () => {
    expect(foundBy('cache')).toEqual([1])
    expect(foundBy('feat/')).toEqual([2])
  })

  it('finds a run by its repository, its number and its commit', () => {
    expect(foundBy('shop')).toEqual([1])
    expect(foundBy('#318')).toEqual([1])
    expect(foundBy('1a7e5d3')).toEqual([2])
  })

  it('finds an update of Dependabot by the words of its row', () => {
    const title = 'go_modules in /. - Update #18107'
    expect(matchesSearch(run({ workflow: 'Dependabot', title }), 'Go modules')).toBe(true)
  })
})

describe('statusOptions', () => {
  it('says how many runs each choice shows', () => {
    const runs = [run({}), run({ conclusion: 'failure' }), run({ status: 'queued', conclusion: '' })]
    expect(statusOptions(countsOf(runs)).map((o) => o.label)).toEqual([
      'All',
      'Running 1',
      'Failed 1',
      'Passed 1',
    ])
  })

  it('keeps the place of the numbers before the first answer', () => {
    expect(statusOptions(undefined).map((o) => o.label.length)).toEqual([3, 11, 10, 10])
  })

  it('leaves the numbers out of a narrow bar', () => {
    expect(statusOptions(countsOf([]), true).map((o) => o.label)).toEqual([
      'All',
      'Running',
      'Failed',
      'Passed',
    ])
  })
})

describe('activeFirst', () => {
  it('puts what still runs before the rest and keeps their order', () => {
    const runs = [run({ id: 1 }), run({ id: 2, status: 'in_progress', conclusion: '' }), run({ id: 3 })]
    expect(activeFirst(runs).map((r) => r.id)).toEqual([2, 1, 3])
  })
})
