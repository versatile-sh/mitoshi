import { describe, expect, it } from 'vite-plus/test'
import demoMonth from '../../../public/demo/cost/month.json'
import demoShop from '../../../public/demo/cost/month/web-shop-all-all.json'
import demoWindow from '../../../public/demo/cost/window.json'
import {
  budgetsOf,
  costSeries,
  foldBands,
  monthLines,
  nameOfShare,
  readCostMonth,
  readCostWindow,
  STACK_PARTS,
  type Band,
} from './window'

const window = readCostWindow(demoWindow)
const month = readCostMonth(demoMonth)
const sum = (all: readonly number[]): number => all.reduce((a, b) => a + b, 0)
const band = (name: string, micros: number[], other = 0): Band => ({
  name,
  other,
  micros,
  total: sum(micros),
})

describe('the cost of a window', () => {
  it('adds up to the same total by repository, workflow and runner class', () => {
    for (const by of ['repositories', 'workflows', 'runners'] as const) {
      expect(sum(window.bands[by].map((b) => b.total)), by).toBe(window.total)
      expect(sum(window.tables[by].map((r) => r.micros)), by).toBe(window.total)
      for (const b of window.bands[by]) expect(sum(b.micros), b.name).toBe(b.total)
    }
  })

  it('counts what was lost out of the total', () => {
    const { reruns, cancelled, rounding, micros } = window.lost
    expect(micros).toBeGreaterThanOrEqual(Math.max(reruns.micros, cancelled.micros, rounding.micros))
    expect(micros).toBeLessThan(window.total)
  })

  it('names a row by what it stands for', () => {
    expect(nameOfShare({ repo: 'o/r', workflow: 'ci', runner: '' })).toBe('o/r · ci')
    expect(nameOfShare({ repo: '', workflow: '', runner: 'linux' })).toBe('linux')
  })
})

describe('foldBands', () => {
  const bands = [6, 5, 4, 3, 2, 1].map((n) => band(`r${n}`, [n, 0]))
  it('keeps the largest by name and loses no money', () => {
    const folded = foldBands([...bands, band('4 others', [1, 7], 4)])
    expect(folded).toHaveLength(STACK_PARTS)
    expect(folded.at(-1)).toEqual({ name: '6 others', other: 6, micros: [4, 7], total: 11 })
    expect(sum(folded.map((b) => b.total))).toBe(29)
  })
  it('folds nothing that fits', () => {
    expect(foldBands(bands.slice(0, 5))).toEqual(bands.slice(0, 5))
    expect(foldBands([])).toEqual([])
  })
})

describe('costSeries', () => {
  it('draws at most five parts, in dollars, with the rest in grey', () => {
    const series = costSeries(window, 'repositories')
    expect(series.length).toBeLessThanOrEqual(STACK_PARTS)
    expect(new Set(series.map((s) => s.color)).size).toBe(series.length)
    expect(series.at(-1)).toMatchObject({ key: 'other', color: 'var(--muted)' })
    expect(sum(series.flatMap((s) => s.values.map((v) => v ?? 0)))).toBeCloseTo(window.total / 1e6, 4)
  })
})

describe('the month', () => {
  it('ends the spent line today at what was spent, and starts the expected one there', () => {
    const { spent, expected } = monthLines(month)
    expect(spent[month.today]).toBeCloseTo(month.soFar / 1e6, 4)
    expect(spent[month.today + 1]).toBeNull()
    expect(expected[month.today - 1]).toBeNull()
    expect(expected.at(-1)).toBeCloseTo((month.forecast?.micros ?? 0) / 1e6, 1)
  })
  it('has no expected line without a forecast', () => {
    expect(monthLines({ ...month, forecast: null }).expected.every((v) => v === null)).toBe(true)
  })
  it('lists the budget of everything first and then the ones used most', () => {
    const [first, ...rest] = budgetsOf(month)
    expect(first?.repo).toBe('')
    const used = rest.map((r) => r.budget?.usedPct ?? 0)
    expect(used).toEqual(used.toSorted((a, b) => b - a))
    expect(budgetsOf({ ...month, budget: null })).toHaveLength(rest.length)
  })
  it('calls the budget of one repository by the repository it was asked for', () => {
    expect(budgetsOf(readCostMonth(demoShop, 'o/shop')).map((b) => b.repo)).toEqual(['o/shop'])
  })
  it('keeps the forecast inside its range', () => {
    const f = month.forecast
    expect(f && f.low <= f.micros && f.micros <= f.high).toBe(true)
  })
})

describe('an answer that is not one', () => {
  it('has no money, no forecast and no budget', () => {
    expect(readCostWindow([])).toMatchObject({ total: 0, days: [], microsPerUnit: 1_000_000 })
    expect(readCostWindow({ pulls: { merged: 0 } }).pulls.perPull).toBeNull()
    expect(readCostMonth({ forecast: null, budget: { chance: 'sure' } })).toMatchObject({
      forecast: null,
      budget: { chance: null, crossesOn: null },
    })
  })
})
