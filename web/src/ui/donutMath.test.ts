import { describe, expect, it } from 'vite-plus/test'
import {
  anglesOf,
  arcPath,
  layoutShares,
  MAX_SEGMENTS,
  MIN_ANGLE,
  shareText,
  summaryOf,
  tenthsOf,
} from './donutMath'

const d = (key: string, value: number) => ({ key, label: key, value })

describe('tenthsOf', () => {
  it('adds up to exactly 100 percent when thirds do not divide', () => {
    expect(tenthsOf([1, 1, 1]).reduce((a, b) => a + b, 0)).toBe(1000)
  })

  it('is all zero for a zero total', () => {
    expect(tenthsOf([0, 0])).toEqual([0, 0])
  })
})

describe('anglesOf', () => {
  it('adds up to 360 degrees', () => {
    expect(anglesOf([5, 3, 2]).reduce((a, b) => a + b, 0)).toBeCloseTo(360)
  })

  it('lifts a tiny slice to the minimum angle and keeps the total', () => {
    const a = anglesOf([1000, 1])
    expect(a[1]).toBe(MIN_ANGLE)
    expect(a.reduce((x, y) => x + y, 0)).toBeCloseTo(360)
  })
})

describe('layoutShares', () => {
  it('drops zero, negative and invalid values', () => {
    const l = layoutShares([d('a', 3), d('b', 0), d('c', -2), d('d', Number.NaN)])
    expect(l.slices.map((s) => s.key)).toEqual(['a'])
    expect(l.total).toBe(3)
  })

  it('has no slice for a zero total', () => {
    expect(layoutShares([d('a', 0)])).toEqual({ total: 0, slices: [] })
  })

  it('sorts largest first and sums the percentages to 100', () => {
    const l = layoutShares([d('a', 1), d('b', 2), d('c', 4)])
    expect(l.slices.map((s) => s.key)).toEqual(['c', 'b', 'a'])
    expect(l.slices.reduce((s, x) => s + x.tenths, 0)).toBe(1000)
  })

  it('keeps the order it is given when asked to, so that several bars compare', () => {
    const l = layoutShares(
      [d('failed', 1), d('none', 0), d('passed', 4), d('running', 2)],
      MAX_SEGMENTS,
      true,
    )
    expect(l.slices.map((s) => s.key)).toEqual(['failed', 'passed', 'running'])
  })

  it('folds the tail past six segments into one Other', () => {
    const l = layoutShares(Array.from({ length: 9 }, (_, i) => d(`s${i}`, 10 - i)))
    expect(l.slices).toHaveLength(MAX_SEGMENTS)
    const other = l.slices.at(-1)
    expect(other?.other).toBe(true)
    expect(other?.label).toBe('Other')
    expect(other?.value).toBe(5 + 4 + 3 + 2)
    expect(l.slices.reduce((s, x) => s + x.tenths, 0)).toBe(1000)
  })

  it('keeps six segments as they are', () => {
    const l = layoutShares(Array.from({ length: 6 }, (_, i) => d(`s${i}`, i + 1)))
    expect(l.slices.some((s) => s.other)).toBe(false)
  })

  it('walks the angles around the ring without a gap', () => {
    const l = layoutShares([d('a', 1), d('b', 1)])
    expect(l.slices[0]?.start).toBe(0)
    expect(l.slices[1]?.start).toBeCloseTo(l.slices[0]?.end ?? -1)
    expect(l.slices[1]?.end).toBeCloseTo(360)
  })
})

describe('text', () => {
  it('shows whole numbers from ten percent and one decimal below', () => {
    expect(shareText(500)).toBe('50%')
    expect(shareText(35)).toBe('3.5%')
    expect(shareText(30)).toBe('3%')
  })

  it('summarises an empty chart as no data', () => {
    expect(summaryOf('Runs', layoutShares([]), String)).toBe('Runs: no data')
  })

  it('draws a large arc flag past half a turn', () => {
    expect(arcPath(0, 200, 10, 50)).toContain('0 1 1')
    expect(arcPath(0, 90, 10, 50)).toContain('0 0 1')
  })
})
