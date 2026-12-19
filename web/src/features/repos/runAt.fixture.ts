import type { RunSummary } from '../../model/types'

export const runAt = (created_at: string): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at,
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})
