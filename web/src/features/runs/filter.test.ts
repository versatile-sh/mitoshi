import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { filterRuns, mergeRuns } from './filter'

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

describe('filterRuns', () => {
  const runs = [
    run({ id: 1, title: 'Fix cache' }),
    run({ id: 2, status: 'in_progress', conclusion: '' }),
    run({ id: 3, conclusion: 'failure', branch: 'feat/x' }),
  ]
  it('keeps running runs', () => {
    expect(filterRuns(runs, 'running', '').map((r) => r.id)).toEqual([2])
  })
  it('keeps failures', () => {
    expect(filterRuns(runs, 'failed', '').map((r) => r.id)).toEqual([3])
  })
  it('searches title and branch', () => {
    expect(filterRuns(runs, 'all', 'cache').map((r) => r.id)).toEqual([1])
    expect(filterRuns(runs, 'all', 'feat/').map((r) => r.id)).toEqual([3])
  })
})

describe('mergeRuns', () => {
  it('drops a run reported by two lists, keeps running first, then newest first', () => {
    const old = run({ id: 1, created_at: '2026-12-01T00:00:00Z' })
    const fresh = run({ id: 2, repo: 'o/s', created_at: '2026-12-10T00:00:00Z' })
    const live = run({ id: 3, status: 'in_progress', conclusion: '', created_at: '2026-12-02T00:00:00Z' })
    const ids = mergeRuns([
      [old, live],
      [fresh, old],
    ]).map((r) => r.id)
    expect(ids).toEqual([3, 2, 1])
  })
})
