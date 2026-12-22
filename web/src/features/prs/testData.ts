import type { RunSummary } from '../../model/types'
import type { Check, PrCommit, PrContext, PrDetail, PrSummary } from './types'

export const sha = (first: string): string => first.padEnd(40, '0')

/** A finished, green pull request run; give the fields a test is about. */
export const listedRun = (id: number, workflow: string, over: Partial<RunSummary> = {}): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id,
  attempt: 1,
  number: id,
  workflow,
  branch: 'feat/x',
  sha: sha('abc1234'),
  event: 'pull_request',
  title: '',
  actor: 'amy',
  url: '',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  cost_usd: null,
  ...over,
})

/** The same run while it goes: it has no conclusion yet. */
export const goingRun = (id: number, workflow: string): RunSummary => {
  const { conclusion: _none, ...run } = listedRun(id, workflow, { status: 'in_progress' })
  return run
}

export const prSummary = (over: Partial<PrSummary> = {}): PrSummary => ({
  repo: 'o/r',
  number: 7,
  title: 'Speed up shards',
  author: 'amy',
  branch: 'feat/x',
  base: 'main',
  state: 'open',
  draft: false,
  url: 'https://github.com/o/r/pull/7',
  updated_at: '2026-12-18T10:00:00Z',
  head_sha: sha('abc1234'),
  checks: {
    total: 0,
    success: 0,
    failure: 0,
    running: 0,
    queued: 0,
    skipped: 0,
    cancelled: 0,
    state: 'neutral',
    required_failing: [],
  },
  ...over,
})

export const prCheck = (id: number, name: string, over: Partial<Check> = {}): Check => ({
  id,
  name,
  app: 'GitHub Actions',
  status: 'completed',
  conclusion: 'success',
  duration_s: 5,
  url: '',
  required: false,
  annotations_count: 0,
  ...over,
})

export const prDetail = (over: Partial<PrDetail> = {}): PrDetail => ({
  pr: prSummary(),
  runs: [],
  checks: [],
  ...over,
})

export const prCommit = (runs: RunSummary[], over: Partial<PrCommit> = {}): PrCommit => ({
  sha: sha('abc1234'),
  head: false,
  runs,
  ...over,
})

/** What GitHub says of a branch that cannot be merged. */
export const inConflictContext: PrContext = {
  available: true,
  mergeable: 'CONFLICTING',
  merge_state: 'DIRTY',
  closing: [],
  reviews: [],
}
