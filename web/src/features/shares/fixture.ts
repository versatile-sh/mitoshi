import type { RunSummary } from '../../model/types'

export const runOf = (over: Partial<RunSummary> = {}): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-01-01T00:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})
