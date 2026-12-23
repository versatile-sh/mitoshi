import { describe, expect, it } from 'vite-plus/test'
import { failedOf, isFew, outOf, ratesOf, ratesOver } from './rates'

const some = (n: number, conclusion: string, status = 'completed') =>
  Array.from({ length: n }, () => ({ status, conclusion }))

describe('ratesOver', () => {
  describe('when runs were cancelled, skipped or still run', () => {
    it('counts only those that passed or failed', () => {
      const runs = [
        ...some(12, 'success'),
        ...some(20, 'failure'),
        ...some(6, 'timed_out'),
        ...some(21, 'cancelled'),
        ...some(3, 'skipped'),
        ...some(2, 'action_required'),
        ...some(4, '', 'in_progress'),
      ]
      const rates = ratesOver(runs)
      expect(rates).toMatchObject({ passed: 12, failed: 26, of: 38 })
      expect(rates.failedPct).toBeCloseTo(68.42, 2)
      expect(rates.passedPct! + rates.failedPct!).toBeCloseTo(100, 6)
    })
  })

  describe('when no run passed or failed', () => {
    it('has no rate, which is not a rate of zero', () => {
      expect(ratesOver(some(3, 'cancelled'))).toMatchObject({ of: 0, passedPct: null, failedPct: null })
      expect(ratesOver([])).toMatchObject({ of: 0, passedPct: null, failedPct: null })
    })
  })
})

describe('outOf', () => {
  it('says of how many runs a rate is', () => {
    expect(outOf(26, ratesOf(13, 26))).toBe('26 of 39 runs')
    expect(outOf(1, ratesOf(0, 1))).toBe('1 of 1 run')
    expect(outOf(656, ratesOf(656, 1_230))).toBe('656 of 1,886 runs')
    expect(outOf(0, ratesOf(0, 0))).toBe('No run passed or failed')
  })
})

describe('isFew', () => {
  it('holds under five runs, where a share says nothing yet', () => {
    expect([0, 1, 4, 5, 40].filter((n) => isFew(ratesOf(n, 0)))).toEqual([0, 1, 4])
  })
})

describe('failedOf', () => {
  it('says how many of them failed', () => {
    expect(failedOf(ratesOf(13, 26))).toBe('26 of 39 runs failed')
    expect(failedOf({ failed: 2_231, of: 34_015 })).toBe('2,231 of 34,015 runs failed')
    expect(failedOf(ratesOf(0, 0))).toBe('No run passed or failed')
  })
})
