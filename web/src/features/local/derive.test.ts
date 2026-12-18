import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { groupCommands } from './derive'

const run = (over: Partial<RunSummary> & { id: number }): RunSummary => ({
  provider: 'local',
  repo: 'local/app',
  attempt: 1,
  workflow: 'unit',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

describe('groupCommands', () => {
  it('returns nothing without runs', () => {
    expect(groupCommands([])).toEqual([])
  })

  it('groups runs by the command name and keeps the newest as the latest', () => {
    const groups = groupCommands([
      run({ id: 1, created_at: '2026-12-18T10:00:00Z' }),
      run({ id: 2, created_at: '2026-12-18T11:00:00Z' }),
      run({ id: 3, workflow: 'lint', created_at: '2026-12-18T12:00:00Z' }),
    ])
    expect(groups.map((g) => [g.name, g.runs, g.latest.id])).toEqual([
      ['lint', 1, 3],
      ['unit', 2, 2],
    ])
  })

  it('counts failures and the median over finished runs only', () => {
    const [g] = groupCommands([
      run({ id: 1, duration_s: 10 }),
      run({ id: 2, duration_s: 30, conclusion: 'failure' }),
      run({ id: 3, duration_s: 20 }),
      run({ id: 4, status: 'in_progress', duration_s: 999 }),
    ])
    expect(g).toMatchObject({ runs: 4, finished: 3, failed: 1, p50: 20 })
  })
})
