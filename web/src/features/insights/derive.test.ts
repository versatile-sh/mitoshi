import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import { groupByDetector, narrowGroups, totalsOf } from './derive'
import { readFindings, type FindingGroup } from './types'

const group = (over: Partial<FindingGroup>): FindingGroup => ({
  detector: 'PAR001',
  target: 'test-shard',
  repo: 'o/a',
  workflow: 'ci',
  title: 'Shard imbalance',
  severity: 'high',
  count: 2,
  runs: 2,
  saving_s: 100,
  saving_usd: 0,
  first_seen: '2026-12-17T10:00:00Z',
  last_seen: '2026-12-18T10:00:00Z',
  trend: 'steady',
  worst: { repo: 'o/a', run_id: 1, attempt: 1, saving_s: 60 },
  ...over,
})

describe('groupByDetector', () => {
  it('sums occurrences and savings per detector, biggest savings first', () => {
    const out = groupByDetector([
      group({}),
      group({ repo: 'o/b', severity: 'critical', count: 1, saving_s: 50, saving_usd: 0.5 }),
      group({ detector: 'SET001', saving_s: 400, count: 1 }),
    ])
    expect(out.map((g) => g.detector)).toEqual(['SET001', 'PAR001'])
    expect(out[1]).toMatchObject({
      count: 3,
      repos: ['o/a', 'o/b'],
      severity: 'critical',
      seconds: 150,
      usd: 0.5,
    })
    expect(out[1]?.groups[0]?.repo).toBe('o/b')
  })

  it('has no groups without findings', () => {
    expect(groupByDetector([])).toEqual([])
  })

  it('sums the totals', () => {
    const totals = totalsOf(
      groupByDetector([group({}), group({ detector: 'SET001', count: 1, saving_s: 5 })]),
    )
    expect(totals).toEqual({ findings: 3, detectors: 2, seconds: 105, usd: 0 })
  })
})

describe('narrowGroups', () => {
  const groups = [group({}), group({ repo: 'o/b', workflow: 'lint' })]

  it('keeps everything without variables', () => {
    expect(narrowGroups(groups, readVariables(''))).toHaveLength(2)
  })

  it('keeps the selected repositories and workflows', () => {
    expect(narrowGroups(groups, readVariables('?var-repo=o/b')).map((g) => g.repo)).toEqual(['o/b'])
    expect(narrowGroups(groups, readVariables('?var-workflow=ci')).map((g) => g.workflow)).toEqual(['ci'])
  })
})

describe('readFindings', () => {
  it('keeps valid groups and reads the coverage', () => {
    const r = readFindings({
      groups: [group({}), { detector: 1 }],
      coverage: { runs_considered: 4, runs_analysed: 3, runs_failed: 1, truncated: true },
    })
    expect(r.groups).toHaveLength(1)
    expect(r.totals).toMatchObject({ findings: 2, groups: 1, saving_s: 100 })
    expect(r.coverage).toEqual({ runs_considered: 4, runs_analysed: 3, runs_failed: 1, truncated: true })
  })

  it('survives a body that is not a report', () => {
    expect(readFindings(null).groups).toEqual([])
    expect(readFindings({ groups: 'x' }).coverage.runs_analysed).toBe(0)
  })
})
