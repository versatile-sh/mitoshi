import { describe, expect, it } from 'vite-plus/test'
import type { JobView, RunView } from '../../model/types'
import { drift, lanes, overallPct } from './derive'

const job = (over: Partial<JobView>): JobView => ({
  id: 1,
  name: 'j',
  status: 'completed',
  created_at: '2026-12-18T00:00:00Z',
  queue_s: 0,
  duration_s: 10,
  offset_s: 0,
  critical: false,
  billed_min: 1,
  step_views: [],
  ...over,
})

const analysis: RunView['analysis'] = {
  schema: 'v1',
  engine: 'test',
  at: '2026-12-18T00:00:00Z',
  status: 'in_progress',
  run: { provider: 'github', repo: 'o/r', id: 1, attempt: 1 },
  findings: [],
  totals: {
    wall_s: 0,
    runner_s: 0,
    queue_s: 0,
    billed_min: null,
    cost_usd: null,
    saved_s: null,
    saved_usd: null,
    critical_path: null,
  },
  coverage: { sources: [], skipped: [] },
}

const view = (jobsList: JobView[], status: RunView['run']['status'] = 'in_progress'): RunView => ({
  run: {
    provider: 'github',
    repo: 'o/r',
    id: 1,
    attempt: 1,
    workflow: 'ci',
    status,
    created_at: '2026-12-18T00:00:00Z',
  },
  jobs: jobsList,
  shards: [
    {
      group: 'race',
      job_ids: [2, 3],
      duration_s: [10, 30],
      mean_s: 20,
      max_s: 30,
      ratio: 1.5,
      cv: 0.5,
      ideal_s: 20,
      balanced: false,
    },
  ],
  analysis,
  elapsed_s: 0,
  eta_s: 0,
  has_samples: false,
  rev: 1,
  at: '2026-12-18T00:00:00Z',
})

describe('lanes', () => {
  it('groups shards and keeps single jobs apart', () => {
    const v = view([
      job({ id: 1, name: 'lint' }),
      job({ id: 3, group: 'race', index: 1 }),
      job({ id: 2, group: 'race', index: 0 }),
    ])
    const ls = lanes(v)
    expect(ls.map((l) => l.label)).toEqual(['lint', 'race'])
    expect(ls[1]?.jobs.map((j) => j.id)).toEqual([2, 3])
    expect(ls[1]?.balanced).toBe(false)
  })
})

describe('overallPct', () => {
  it('averages job progress and caps a running run below 100', () => {
    const v = view([
      job({}),
      job({ id: 2, status: 'in_progress', progress: { level: 'estimated', pct: 50, basis: '', eta_s: 5 } }),
    ])
    expect(overallPct(v)).toBe(75)
  })
})

describe('drift', () => {
  it('is capped so a stale snapshot does not run away', () => {
    expect(drift(view([]), Date.parse('2026-12-18T01:00:00Z'))).toBe(60)
    expect(drift(view([], 'completed'), Date.parse('2026-12-18T01:00:00Z'))).toBe(0)
  })
})
