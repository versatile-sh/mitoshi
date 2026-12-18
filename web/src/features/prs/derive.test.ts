import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { groupChecks, rollupSummary, rollupText, selectPrs, viewCounts } from './derive'
import type { Check, CheckRollup, PrState, PrSummary } from './types'

const rollup = (extra: Partial<CheckRollup> = {}): CheckRollup => ({
  total: 30,
  success: 21,
  failure: 2,
  running: 4,
  queued: 1,
  skipped: 1,
  cancelled: 1,
  state: 'failure',
  required_failing: [],
  ...extra,
})

const pr = (number: number, state: PrState, updated: string, repo = 'o/r'): PrSummary => ({
  repo,
  number,
  title: `PR ${number}`,
  author: 'dev',
  branch: 'feat/x',
  base: 'main',
  state,
  draft: false,
  url: '',
  updated_at: updated,
  head_sha: 'abcdef1234',
  checks: rollup(),
})

const prs = [
  pr(1, 'open', '2026-12-18T10:00:00Z'),
  pr(2, 'merged', '2026-12-18T12:00:00Z'),
  pr(3, 'closed', '2026-12-18T11:00:00Z'),
  pr(4, 'open', '2026-12-18T13:00:00Z', 'other/repo'),
  pr(5, 'open', '2026-12-18T14:00:00Z'),
]

describe('selectPrs', () => {
  it('keeps one repository and sorts by recent update', () => {
    expect(selectPrs(prs, 'o/r', 'all').map((p) => p.number)).toEqual([5, 2, 3, 1])
  })
  it('splits open from closed and merged', () => {
    expect(selectPrs(prs, 'o/r', 'open').map((p) => p.number)).toEqual([5, 1])
    expect(selectPrs(prs, 'o/r', 'closed').map((p) => p.number)).toEqual([2, 3])
  })
  it('counts each view', () => {
    expect(viewCounts(prs, 'o/r')).toEqual({ open: 2, closed: 2, all: 4 })
  })
})

describe('rollup', () => {
  it('prints passed over total', () => {
    expect(rollupText(rollup())).toBe('21/30')
  })
  it('summarises the non-empty parts', () => {
    expect(rollupSummary(rollup())).toBe(
      '30 checks: 21 passed, 2 failed, 4 running, 1 queued, 2 skipped or cancelled',
    )
    expect(rollupSummary(rollup({ total: 0 }))).toBe('No checks reported yet')
  })
})

const run = (id: number, workflow: string): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id,
  attempt: 1,
  workflow,
  status: 'completed',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

const check = (id: number, name: string, extra: Partial<Check> = {}): Check => ({
  id,
  name,
  app: 'GitHub Actions',
  status: 'completed',
  conclusion: 'success',
  duration_s: 5,
  url: '',
  required: false,
  annotations_count: 0,
  ...extra,
})

describe('groupChecks', () => {
  it('groups by workflow run and puts failures first', () => {
    const groups = groupChecks(
      [
        check(1, 'build', { run_id: 10 }),
        check(2, 'test', { run_id: 20, conclusion: 'failure' }),
        check(3, 'lint', { run_id: 20 }),
        check(4, 'coverage', { app: 'Codecov' }),
      ],
      [run(10, 'release'), run(20, 'ci')],
    )
    expect(groups.map((g) => g.label)).toEqual(['ci', 'release', 'Codecov'])
    expect(groups[0]?.checks.map((c) => c.name)).toEqual(['test', 'lint'])
    expect(groups[0]?.failing).toBe(1)
  })
})
