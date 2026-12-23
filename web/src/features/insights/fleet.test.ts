import { describe, expect, it } from 'vite-plus/test'
import { rankInsights } from './derive'
import {
  filterInsights,
  headlineOf,
  insightsCsv,
  isFiltered,
  narrowCoverage,
  noFilter,
  rankSavings,
  readInsightFilter,
  writeInsightFilter,
} from './fleet'
import { noCoverage, type FindingGroup } from './types'

const group = (over: Partial<FindingGroup>): FindingGroup => ({
  detector: 'PAR001',
  target: 'test-shard',
  repo: 'o/a',
  workflow: 'ci',
  title: 'One of 4 jobs runs longer than the others',
  severity: 'high',
  confidence: 'high',
  count: 2,
  runs: 2,
  saving_s: 100,
  saving_usd: 1,
  per_week_s: 700,
  per_week_usd: 7,
  basis_days: 1,
  occurrence: null,
  first_seen: '2026-12-17T10:00:00Z',
  last_seen: '2026-12-18T10:00:00Z',
  trend: 'steady',
  worst: { repo: 'o/a', run_id: 1, attempt: 1, saving_s: 60 },
  ...over,
})

describe('headlineOf', () => {
  it('counts only the largest finding of each workflow, time and money apart', () => {
    const head = headlineOf([
      group({}),
      group({ detector: 'SET001', per_week_s: 300, per_week_usd: 9 }),
      group({ workflow: 'release', per_week_s: 50, per_week_usd: 1 }),
      group({ repo: 'o/b', per_week_s: 20, per_week_usd: 2 }),
    ])
    expect(head).toEqual({ seconds: 770, usd: 12, weekly: true, short: [] })
  })

  it('names the repositories seen for less than a day and leaves them out of the week', () => {
    const head = headlineOf([group({}), group({ repo: 'o/new', per_week_s: null, per_week_usd: null })])
    expect(head).toMatchObject({ seconds: 700, short: ['o/new'] })
  })

  it('falls back to the range when no repository was seen for a day', () => {
    const head = headlineOf([group({ per_week_s: null, per_week_usd: null })])
    expect(head).toEqual({ seconds: 100, usd: 1, weekly: false, short: [] })
  })

  it('is zero without findings', () => {
    expect(headlineOf([])).toEqual({ seconds: 0, usd: 0, weekly: false, short: [] })
  })
})

describe('rankSavings', () => {
  const groups = [
    group({}),
    group({ detector: 'SET001', per_week_s: 300 }),
    group({ repo: 'o/b', per_week_s: 900 }),
    group({ repo: 'o/c', per_week_s: 0 }),
  ]

  it('adds up to the headline by repository', () => {
    const rows = rankSavings(groups, (g) => g.repo)
    expect(rows.map((r) => [r.id, r.seconds])).toEqual([
      ['o/b', 900],
      ['o/a', 700],
    ])
    expect(rows.reduce((n, r) => n + r.seconds, 0)).toBe(headlineOf(groups).seconds)
  })

  it('counts each detector alone, largest first', () => {
    expect(rankSavings(groups, (g) => g.detector).map((r) => [r.id, r.seconds])).toEqual([
      ['PAR001', 1600],
      ['SET001', 300],
    ])
  })
})

describe('the filters of the list', () => {
  const list = rankInsights([
    group({ severity: 'critical' }),
    group({ detector: 'SET001', severity: 'low', new: true }),
    group({ detector: 'CAC001', severity: 'info' }),
  ])
  const shown = (query: string): string[] =>
    filterInsights(list, readInsightFilter(new URLSearchParams(query))).map((i) => i.detector)

  it('keeps everything without one', () => {
    expect(shown('')).toHaveLength(3)
    expect(isFiltered(noFilter)).toBe(false)
  })

  it('counts critical as high and info as low', () => {
    expect(shown('severity=high')).toEqual(['PAR001'])
    expect(shown('severity=low').toSorted()).toEqual(['CAC001', 'SET001'])
    expect(shown('severity=high&severity=low')).toHaveLength(3)
  })

  it('narrows by detector and by what is new', () => {
    expect(shown('detector=CAC001&detector=PAR001').toSorted()).toEqual(['CAC001', 'PAR001'])
    expect(shown('new=1')).toEqual(['SET001'])
    expect(shown('new=1&detector=PAR001')).toEqual([])
  })

  it('ignores a severity it does not know', () => {
    expect(readInsightFilter(new URLSearchParams('severity=urgent&severity=medium')).severities).toEqual([
      'medium',
    ])
  })

  it('writes one filter and leaves the others alone', () => {
    const q = new URLSearchParams('severity=high&detector=PAR001&new=1')
    writeInsightFilter(q, { severities: ['low'] })
    expect(q.toString()).toBe('detector=PAR001&new=1&severity=low')
    writeInsightFilter(q, noFilter)
    expect(q.toString()).toBe('')
  })
})

describe('narrowCoverage', () => {
  const coverage = {
    ...noCoverage,
    runs_considered: 30,
    runs_analysed: 20,
    runs_unread: 9,
    repos: [
      { repo: 'o/a', analysed: 12, unread: 4, failed: 1, pending: 2, compared: 5 },
      { repo: 'o/b', analysed: 8, unread: 5, failed: 0, pending: 7, compared: 0 },
    ],
  }

  it('counts the picked repositories alone', () => {
    expect(narrowCoverage(coverage, ['o/a'])).toMatchObject({
      runs_considered: 15,
      runs_analysed: 12,
      runs_failed: 1,
      runs_unread: 4,
      pending: 2,
      compared: 5,
    })
  })

  it('is the whole answer with nothing picked, or when it is not told by repository', () => {
    expect(narrowCoverage(coverage, [])).toBe(coverage)
    const old = { ...coverage, repos: [] }
    expect(narrowCoverage(old, ['o/a'])).toBe(old)
  })
})

describe('insightsCsv', () => {
  it('writes one line per insight, with unknown figures empty and a formula made harmless', () => {
    const [head, line] = insightsCsv(
      rankInsights([group({ per_week_s: null, per_week_usd: null, title: '=2+2' })]),
    ).split('\r\n')
    expect(head).toMatch(/^repository,workflows,detector,name,finding,severity/)
    expect(line).toMatch(/^o\/a,ci,PAR001,Uneven split,'=2\+2,high,high,no,steady,2,2,,,100,1,/)
  })
})
