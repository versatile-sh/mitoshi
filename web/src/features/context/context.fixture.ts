import type { JobView, Run, RunSummary, RunView, StepView } from '../../model/types'
import type { Follow } from '../follow/types'
import type { TestFacts } from './held'

export const key = { repo: 'acme/web', id: 42, attempt: 1 }

export const aStep = (number: number, name: string, more: Partial<StepView> = {}): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion: 'success',
  duration_s: 1,
  pct_of_job: 10,
  kind: 'other',
  ...more,
})

export const aJob = (id: number, more: Partial<JobView> = {}): JobView => ({
  id,
  name: `job ${id}`,
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-22T10:00:00Z',
  started_at: '2026-12-22T10:00:01Z',
  queue_s: 1,
  duration_s: 60,
  offset_s: 0,
  critical: false,
  billed_min: 1,
  step_views: [],
  ...more,
})

const aRun: Run = {
  ...key,
  provider: 'github',
  workflow: 'ci',
  workflow_path: '.github/workflows/ci.yml',
  branch: 'fix/cart',
  url: 'https://github.com/acme/web/actions/runs/42',
  status: 'completed',
  conclusion: 'failure',
  created_at: '2026-12-22T10:00:00Z',
}

export const aView = (jobs: JobView[] = [], more: Partial<Run> = {}): RunView => {
  const run = { ...aRun, ...more }
  return {
    run,
    jobs,
    shards: null,
    analysis: {
      schema: '1',
      run: { provider: run.provider, repo: run.repo, id: run.id, attempt: run.attempt },
      status: run.status,
      totals: {
        wall_s: 60,
        runner_s: 60,
        queue_s: 1,
        billed_min: null,
        cost_usd: null,
        saved_s: null,
        saved_usd: null,
        critical_path: null,
      },
      coverage: { sources: null, skipped: null },
      findings: null,
      engine: 'test',
      at: '2026-12-22T10:01:00Z',
    },
    elapsed_s: 60,
    eta_s: 0,
    has_samples: false,
    rev: 1,
    at: '2026-12-22T10:01:00Z',
  }
}

export const aSummary = (more: Partial<RunSummary> = {}): RunSummary => ({
  ...key,
  provider: 'github',
  workflow: 'ci',
  branch: 'fix/cart',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-22T10:00:00Z',
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...more,
})

export const aFollow = (more: Partial<Follow> = {}): Follow => ({
  ...key,
  number: 12,
  workflow: 'ci',
  title: 'fix: the cart',
  branch: 'fix/cart',
  status: 'in_progress',
  conclusion: '',
  startedAt: '2026-12-22T10:00:00Z',
  endedAt: '',
  jobsDone: 3,
  jobsTotal: 12,
  jobsFailed: 0,
  expectedS: 600,
  sinks: [],
  note: '',
  ...more,
})

export const aTest: TestFacts = {
  id: 'abc',
  framework: 'vitest',
  spec: 'src/cart.test.ts',
  project: '',
  title_path: ['cart', 'adds a price'],
  line: 0,
  quarantine: null,
}
