import { describe, expect, it } from 'vite-plus/test'
import { bps, money, reportUsd, totalMicros } from './derive'
import demoCost from '../../../public/demo/cost.json'
import { readCost, type CostReport, type CostRow } from './types'

const row = (over: Partial<CostRow> = {}): CostRow => ({
  repo: 'o/r',
  workflow: 'ci',
  job: '',
  runner: '',
  jobs: 1,
  minutes: 2,
  billableMinutes: 2,
  costMicros: 12000,
  selfHostedMinutes: 0,
  selfHostedCostMicros: 0,
  ...over,
})

describe('money', () => {
  it('formats micro-dollars once: cents from a dollar up, up to four decimals below it', () => {
    expect(money(12000)).toBe('$0.012')
    expect(money(6000)).toBe('$0.006')
    expect(money(1500)).toBe('$0.0015')
    expect(money(500000)).toBe('$0.50')
    expect(money(106000)).toBe('$0.106')
    expect(money(1_250_000)).toBe('$1.25')
    expect(money(0)).toBe('$0.00')
  })
})

describe('totalMicros', () => {
  it('adds hosted and self-hosted cost', () => {
    expect(totalMicros(row({ costMicros: 30000, selfHostedCostMicros: 10000 }))).toBe(40000)
  })
})

describe('bps', () => {
  it('shows a decimal under ten percent and whole percents above', () => {
    expect(bps(484)).toBe('4.8%')
    expect(bps(4843)).toBe('48%')
    expect(bps(10000)).toBe('100%')
  })
})

describe('readCost', () => {
  it('reads the report, keeping micro-units as integers', () => {
    const r = readCost({
      currency: 'USD',
      micros_per_unit: 1000000,
      prices_version: 3,
      totals: {
        jobs: 2,
        minutes: 3,
        billable_minutes: 4,
        cost_micros: 24000,
        self_hosted_minutes: 1,
        self_hosted_cost_micros: 0,
      },
      repositories: [{ repo: 'o/r', jobs: 2, cost_micros: 24000 }],
      trend: [{ day: '2026-12-01', jobs: 2, cost_micros: 24000 }],
      drivers: [{ repo: 'o/r', workflow: 'ci', job: 'unit', share_bps: 10000 }],
      coverage: { runs_considered: 1, runs_analysed: 1, runs_failed: 0, truncated: false },
    })
    expect(r.pricesVersion).toBe(3)
    expect(r.totals.costMicros).toBe(24000)
    expect(r.trend[0]?.day).toBe('2026-12-01')
    expect(r.drivers[0]?.shareBps).toBe(10000)
    expect(r.workflows).toEqual([])
  })
  it('refuses a body that is not an object', () => {
    expect(() => readCost(null)).toThrow()
    expect(() => readCost([])).toThrow()
  })
})

const report = (totals: CostRow, microsPerUnit = 1_000_000): CostReport => ({
  currency: 'USD',
  microsPerUnit,
  pricesVersion: 1,
  totals,
  repositories: [],
  workflows: [],
  runners: [],
  trend: [],
  drivers: [],
  coverage: { runsConsidered: 1, runsAnalysed: 1, runsFailed: 0, truncated: false, pending: 0 },
})
describe('reportUsd', () => {
  it('returns the hosted and self-hosted total in whole units', () => {
    expect(reportUsd(report(row({ costMicros: 16_000_000, selfHostedCostMicros: 20_000 })))).toBe(16.02)
  })
  it('is null when nothing was priced', () => {
    expect(reportUsd(report(row({ jobs: 0, costMicros: 0 })))).toBeNull()
  })
})

const sum = (rows: readonly CostRow[]) => rows.reduce((a, r) => a + totalMicros(r), 0)

describe('a cost report', () => {
  const demo = readCost(demoCost)

  it('has the same total in every roll-up', () => {
    const total = totalMicros(demo.totals)
    expect(sum(demo.repositories)).toBe(total)
    expect(sum(demo.workflows)).toBe(total)
    expect(sum(demo.runners)).toBe(total)
    expect(sum(demo.trend)).toBe(total)
  })
})
