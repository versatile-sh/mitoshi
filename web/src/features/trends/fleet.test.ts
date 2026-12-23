import { describe, expect, it } from 'vite-plus/test'
import demo from '../../../public/demo/trends/fleet.json'
import {
  bySwing,
  markText,
  moved,
  readFleetTrends,
  resultNote,
  resultsOver,
  rollingRate,
  runsOf,
  timedNote,
  wayOf,
  type Bucket,
} from './fleet'

const bucket = (success: number, failure = 0, cancelled = 0, other = 0): Bucket => ({
  at: '2026-12-10T00:00:00Z',
  runs: success + failure + cancelled + other,
  success,
  failure,
  cancelled,
  other,
  p50: success + failure > 0 ? 60 : null,
  p95: success + failure > 0 ? 90 : null,
  successPct: null,
})

const fleet = readFleetTrends(demo)

describe('resultsOver', () => {
  it('puts the failures on the baseline and adds up to every run', () => {
    const series = resultsOver(fleet.buckets)
    expect(series.map((s) => s.label)).toEqual(['Failed', 'Cancelled or skipped', 'Passed'])
    expect(series.reduce((n, s) => n + Number(s.total), 0)).toBe(fleet.totals.now.runs)
  })
  it('has no part for cancelled runs when there are none', () => {
    expect(resultsOver([bucket(3, 1), bucket(2)]).map((s) => [s.label, s.total])).toEqual([
      ['Failed', '1'],
      ['Passed', '5'],
    ])
  })
})

describe('rollingRate', () => {
  it('does not draw one failure of a quiet night as a collapse', () => {
    const rate = rollingRate([bucket(20), bucket(0, 1), bucket(1)])
    expect(rate[1]).toBeCloseTo((100 * 20) / 21)
    expect(rate[2]).toBeCloseTo((100 * 21) / 22)
  })
  it('has a gap where no run finished and before enough of them were seen', () => {
    expect(rollingRate([bucket(2), bucket(0, 0, 4), bucket(18, 2)])).toEqual([null, null, 90])
  })
  it('shows what there is when there are few runs', () => {
    expect(rollingRate([bucket(1, 1)])).toEqual([50])
    expect(rollingRate([])).toEqual([])
  })
})

describe('the notes of an interval', () => {
  it('tell no run from no run that passed or failed', () => {
    expect(timedNote(bucket(0))).toBe('No run finished in this interval')
    expect(timedNote(bucket(0, 0, 3))).toBe('No run passed or failed in this interval')
    expect(timedNote(bucket(1, 2))).toBe('3 runs passed or failed')
    expect(timedNote({ ...bucket(1), p50: null })).toBe('Every run of this interval was started again')
    expect(resultNote(bucket(0, 0, 3))).toBe('No run passed or failed in this interval')
    expect(resultNote(bucket(3, 1))).toBe('3 of 4 passed in this interval')
    expect(timedNote(undefined)).toBeNull()
    expect(resultNote(undefined)).toBeNull()
  })
})

describe('a change', () => {
  const [first] = fleet.changes
  it('says since which run, in which direction and on which runs', () => {
    expect(first).toBeDefined()
    if (!first) return
    expect(first.run.id).toBeGreaterThan(0)
    expect(first.sha).not.toBe('')
    expect(wayOf(first)).toBe(first.after > first.before ? 'slower' : 'faster')
    expect(markText(first, false)).toMatch(/^[+-−]\d/)
    expect(markText(first, true)).toContain(first.workflow)
    expect(runsOf({ ...first, event: 'push', ref: 'default' })).toBe('pushes to the default branch')
    expect(runsOf({ ...first, event: 'repository_dispatch' })).toBe('repository dispatch runs')
    expect(runsOf({ ...first, event: '' })).toBe('runs')
  })
})

describe('moved', () => {
  const g = fleet.totals
  it('has no word when either side has too few runs', () => {
    expect(moved({ ...g, deltaPct: null })).toBeNull()
    expect(moved({ ...g, deltaS: null })).toBeNull()
  })
  it('calls less than two percent steady, and slower bad', () => {
    expect(moved({ ...g, deltaPct: 1.9, deltaS: 3 })).toMatchObject({ text: 'steady', tone: 'neutral' })
    expect(moved({ ...g, deltaPct: 20, deltaS: 60 })).toMatchObject({ tone: 'warn', dir: 'up' })
    expect(moved({ ...g, deltaPct: -20, deltaS: -60 })).toMatchObject({ tone: 'ok', dir: 'down' })
  })
})

describe('bySwing', () => {
  it('puts the change that costs the most time first and what cannot be compared last', () => {
    const g = fleet.totals
    const rows = bySwing([
      { ...g, repo: 'o/none', deltaS: null, now: { ...g.now, runs: 500 } },
      { ...g, repo: 'o/small', deltaS: 60, now: { ...g.now, runs: 2 } },
      { ...g, repo: 'o/big', deltaS: -10, now: { ...g.now, runs: 100 } },
    ])
    expect(rows.map((r) => r.repo)).toEqual(['o/big', 'o/small', 'o/none'])
  })
})

describe('readFleetTrends', () => {
  it('reads a broken answer as an empty one', () => {
    const empty = readFleetTrends({ buckets: 'x', changes: [null], totals: 4 })
    expect(empty.buckets).toEqual([])
    expect(empty.totals.now.p50).toBeNull()
    expect(empty.partialBefore).toBeNull()
  })
})
