import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import { groupByDetector, narrowGroups, rankInsights, totalsOf } from './derive'
import { readFindings, readOccurrence, type FindingGroup } from './types'

const group = (over: Partial<FindingGroup>): FindingGroup => ({
  detector: 'PAR001',
  target: 'test-shard',
  repo: 'o/a',
  workflow: 'ci',
  title: 'Shard imbalance',
  severity: 'high',
  confidence: 'high',
  count: 2,
  runs: 2,
  saving_s: 100,
  saving_usd: 0,
  per_week_s: null,
  per_week_usd: null,
  basis_days: 0,
  occurrence: null,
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
      coverage: {
        runs_considered: 5,
        runs_analysed: 3,
        runs_failed: 1,
        runs_unread: 4,
        truncated: true,
        pending: 1,
        compared: 2,
        comparing: 1,
        repos: [{ repo: 'o/a', analysed: 3, unread: 4, compared: 2 }, { repo: 7 }, null],
      },
    })
    expect(r.groups).toHaveLength(1)
    expect(r.totals).toMatchObject({ findings: 2, groups: 1, saving_s: 100 })
    expect(r.coverage).toEqual({
      runs_considered: 5,
      runs_analysed: 3,
      runs_failed: 1,
      runs_unread: 4,
      truncated: true,
      pending: 1,
      compared: 2,
      comparing: 1,
      repos: [{ repo: 'o/a', analysed: 3, unread: 4, failed: 0, pending: 0, compared: 2 }],
    })
  })

  it('puts what an update of Dependabot wastes under Dependabot', () => {
    const workflow = 'go_modules in /. - Update #1810799401'
    expect(readFindings({ groups: [group({ workflow })] }).groups[0]?.workflow).toBe(
      'Dependabot · Go modules',
    )
  })

  it('survives a body that is not a report', () => {
    expect(readFindings(null).groups).toEqual([])
    expect(readFindings({ groups: 'x' }).coverage.runs_analysed).toBe(0)
    expect(readFindings({ groups: [], coverage: { runs_analysed: 2 } }).coverage.pending).toBe(0)
  })
})

describe('rankInsights', () => {
  it('merges the same finding of several workflows into one insight', () => {
    const [one] = rankInsights([
      group({
        workflow: 'ci',
        count: 2,
        runs: 2,
        saving_s: 100,
        per_week_s: 50,
        confidence: 'high',
        trend: 'falling',
      }),
      group({
        workflow: 'release',
        count: 3,
        runs: 3,
        saving_s: 200,
        per_week_s: 70,
        confidence: 'medium',
        trend: 'rising',
        first_seen: '2026-12-16T10:00:00Z',
        last_seen: '2026-12-19T10:00:00Z',
        worst: { repo: 'o/a', run_id: 9, attempt: 1, saving_s: 90 },
        title: 'bigger',
      }),
    ])
    expect(one).toMatchObject({
      workflows: ['ci', 'release'],
      count: 5,
      runs: 5,
      savingS: 300,
      perWeekS: 120,
      impactS: 120,
      confidence: 'medium',
      trend: 'rising',
      title: 'bigger',
      firstSeen: '2026-12-16T10:00:00Z',
      lastSeen: '2026-12-19T10:00:00Z',
    })
    expect(one?.worst.run_id).toBe(9)
  })

  it('calls a merged finding new only when it is new in every workflow', () => {
    const fresh = group({ new: true })
    expect(rankInsights([fresh])[0]?.isNew).toBe(true)
    expect(rankInsights([fresh, group({ workflow: 'release', new: true })])[0]?.isNew).toBe(true)
    expect(rankInsights([fresh, group({ workflow: 'release' })])[0]?.isNew).toBe(false)
  })

  it('keeps findings of different targets or repositories apart', () => {
    expect(
      rankInsights([group({}), group({ target: 'race' }), group({ repo: 'o/b' })]).map((i) => i.key),
    ).toHaveLength(3)
  })

  it('ranks critical first, then by the time per week, then by the time seen', () => {
    const order = rankInsights([
      group({ detector: 'SET001', saving_s: 5000, per_week_s: null }),
      group({ detector: 'PAR001', saving_s: 10, per_week_s: 9000 }),
      group({ detector: 'RES003', severity: 'critical', saving_s: 0, per_week_s: 0 }),
      group({ detector: 'CAC001', saving_s: 3000, per_week_s: null }),
    ]).map((i) => i.detector)
    expect(order).toEqual(['RES003', 'PAR001', 'SET001', 'CAC001'])
  })

  it('has nothing to rank without groups', () => {
    expect(rankInsights([])).toEqual([])
  })
})

describe('readOccurrence', () => {
  const body = {
    id: 'PAR001:g',
    detector: 'PAR001',
    target: 'g',
    job_id: 7,
    step: 3,
    title: 'Shard imbalance',
    severity: 'high',
    confidence: 'high',
    provisional: false,
    vs: 'siblings mean 305 s',
    rule: 'slowest job above 1.25x',
    evidence: { ratio: { v: 2.7, u: 'ratio' }, bad: 'x' },
    savings: { seconds: 518, usd: null, method: 'to the mean' },
    action: { kind: 'rebalance_shards', text: 'Rebalance' },
    untrusted: { group: 'g', n: 3 },
  }

  it('reads a full finding and drops what is malformed', () => {
    const f = readOccurrence(body)
    expect(f).toMatchObject({
      job_id: 7,
      step: 3,
      rule: 'slowest job above 1.25x',
      evidence: { ratio: { v: 2.7, u: 'ratio' } },
      savings: { seconds: 518, usd: null, method: 'to the mean' },
      untrusted: { group: 'g' },
    })
    expect(f?.evidence['bad']).toBeUndefined()
  })

  it('is null for anything that is not a finding', () => {
    expect(readOccurrence(null)).toBeNull()
    expect(readOccurrence({ detector: 'PAR001' })).toBeNull()
    expect(readOccurrence({ ...body, severity: 'urgent' })).toBeNull()
  })

  it('reads a group from an older server that sends no occurrence', () => {
    const { occurrence: _o, confidence: _c, per_week_s: _w, ...old } = group({})
    const r = readFindings({ groups: [old] })
    expect(r.groups[0]).toMatchObject({ occurrence: null, confidence: '', per_week_s: null, basis_days: 0 })
  })
})
