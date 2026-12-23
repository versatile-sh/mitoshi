import type { Finding, JobView, RunView } from '../../model/types'

export const job = (over: Partial<JobView>): JobView => ({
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

export const analysis: RunView['analysis'] = {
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

export const view = (jobsList: JobView[], status: RunView['run']['status'] = 'in_progress'): RunView => ({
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
  analysis: structuredClone(analysis),
  elapsed_s: 0,
  eta_s: 0,
  has_samples: false,
  rev: 1,
  at: '2026-12-18T00:00:00Z',
})

export const finding = (over: Partial<Finding>): Finding => ({
  id: 'F1',
  detector: 'PAR001',
  target: 'portability (macos-15-intel)',
  title: 'One of 3 jobs runs 2.2 times as long as the others',
  severity: 'high',
  confidence: 'high',
  provisional: false,
  vs: 'the 3 jobs took 14m 05s on average',
  evidence: {},
  savings: { seconds: null, usd: null },
  action: { kind: 'split', text: 'Split the work by how long it takes.' },
  ...over,
})
