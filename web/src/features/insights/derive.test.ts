import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { dedupeFindings, groupByDetector, pickRuns, totalsOf } from './derive'
import type { InsightFinding } from './types'

const finding = (over: Partial<InsightFinding>): InsightFinding => ({
  id: 'PAR001:a',
  detector: 'PAR001',
  target: 'job',
  title: 'Shard imbalance',
  severity: 'high',
  confidence: 'high',
  provisional: false,
  vs: '',
  evidence: {},
  savings: { seconds: 100, usd: null },
  action: { kind: 'split', text: 'Split it' },
  repo: 'o/a',
  run_id: 1,
  attempt: 1,
  ...over,
})

const run = (over: Partial<RunSummary>): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 1,
  ...over,
})

describe('pickRuns', () => {
  it('puts runs with findings first, then the newest finished runs', () => {
    const picked = pickRuns([
      run({ id: 1, created_at: '2026-12-18T08:00:00Z' }),
      run({ id: 2, created_at: '2026-12-18T09:00:00Z', findings: 0 }),
      run({ id: 3, created_at: '2026-12-18T10:00:00Z' }),
    ])
    expect(picked.map((p) => p.id)).toEqual([3, 1, 2])
  })

  it('skips runs that have not finished', () => {
    const picked = pickRuns([run({ id: 1, status: 'in_progress', findings: 0 }), run({ id: 2, findings: 0 })])
    expect(picked.map((p) => p.id)).toEqual([2])
  })

  it('caps per repository and in total', () => {
    const many = Array.from({ length: 10 }, (_, i) =>
      run({ id: i + 1, created_at: `2026-12-18T0${i}:00:00Z` }),
    )
    expect(pickRuns(many, 4, 12)).toHaveLength(4)
    const two = [...many, ...many.map((r) => run({ ...r, repo: 'o/b', id: r.id + 100 }))]
    expect(pickRuns(two, 4, 6)).toHaveLength(6)
    expect(pickRuns(two, 4, 12)).toHaveLength(8)
  })
})

describe('dedupeFindings', () => {
  it('drops the same finding of the same run but keeps it for another run', () => {
    const list = [
      finding({}),
      finding({}),
      finding({ run_id: 2 }),
      finding({ id: 'CST001:b', detector: 'CST001' }),
    ]
    expect(dedupeFindings(list)).toHaveLength(3)
  })
})

describe('groupByDetector', () => {
  const list = [
    finding({ id: 'a', severity: 'low', savings: { seconds: 50, usd: 0.1 } }),
    finding({ id: 'b', severity: 'high', repo: 'o/b', savings: { seconds: 70, usd: null } }),
    finding({ id: 'c', detector: 'CST001', severity: 'medium', savings: { seconds: null, usd: null } }),
    finding({ id: 'd', detector: 'REL003', savings: { seconds: 500, usd: null } }),
  ]

  it('groups with count, repos, top severity and savings, biggest savings first', () => {
    const groups = groupByDetector(list)
    expect(groups.map((g) => g.detector)).toEqual(['REL003', 'PAR001', 'CST001'])
    const par = groups[1]
    expect(par?.count).toBe(2)
    expect(par?.repos).toEqual(['o/a', 'o/b'])
    expect(par?.severity).toBe('high')
    expect(par?.seconds).toBe(120)
    expect(par?.usd).toBeCloseTo(0.1)
    expect(par?.findings.map((f) => f.id)).toEqual(['b', 'a'])
  })

  it('has no groups without findings', () => {
    expect(groupByDetector([])).toEqual([])
  })

  it('sums the totals', () => {
    expect(totalsOf(groupByDetector(list))).toEqual({ findings: 4, detectors: 3, seconds: 620, usd: 0.1 })
    expect(totalsOf([])).toEqual({ findings: 0, detectors: 0, seconds: 0, usd: 0 })
  })
})
