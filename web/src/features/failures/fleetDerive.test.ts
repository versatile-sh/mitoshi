import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { failedAt, failedRuns } from './fleetDerive'

const run = (
  id: number,
  conclusion: NonNullable<RunSummary['conclusion']>,
  created_at: string,
): RunSummary => ({
  provider: 'github',
  id,
  attempt: 1,
  repo: 'o/r',
  workflow: 'CI',
  status: 'completed',
  conclusion,
  created_at,
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

describe('failedRuns', () => {
  it('keeps only failed runs, newest first', () => {
    const out = failedRuns([
      run(1, 'failure', '2026-01-01T00:00:00Z'),
      run(2, 'success', '2026-01-03T00:00:00Z'),
      run(3, 'timed_out', '2026-01-02T00:00:00Z'),
    ])
    expect(out.map((r) => r.id)).toEqual([3, 1])
  })
})

describe('failedAt', () => {
  it('adds the duration to the start', () => {
    expect(failedAt(run(1, 'failure', '2026-01-01T00:00:00Z'))).toBe('2026-01-01T00:01:00.000Z')
  })
})
