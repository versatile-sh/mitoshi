import { describe, expect, it } from 'vite-plus/test'
import { grownText, suiteSize } from './size'
import type { TrendDay } from './types'

const day = (tests: number | null, specs: number | null = tests): TrendDay => ({
  day: '2026-12-18',
  runs: 1,
  pass_rate: 1,
  flaky_rate: null,
  p50_ms: null,
  tests,
  specs,
})

describe('suiteSize', () => {
  it('takes the newest day that has a size and compares it with the first', () => {
    expect(suiteSize([day(null), day(20, 6), day(90, 9), day(26, 8), day(null)])).toEqual({
      tests: 26,
      specs: 8,
      grown: 6,
    })
  })

  it('claims no growth from one day', () => {
    const size = suiteSize([day(null), day(26, 8)])
    expect(size).toEqual({ tests: 26, specs: 8, grown: null })
    expect(size && grownText(size)).toBeUndefined()
  })

  it('has no size when every day misses a part of its runs', () => {
    expect(suiteSize([day(null), day(null)])).toBeNull()
    expect(suiteSize([])).toBeNull()
  })
})

describe('grownText', () => {
  it('writes the sign, and nothing when the size stayed', () => {
    expect(grownText({ tests: 26, specs: 8, grown: 4 })).toBe('+4')
    expect(grownText({ tests: 20, specs: 8, grown: -6 })).toBe('−6')
    expect(grownText({ tests: 20, specs: 8, grown: 0 })).toBeUndefined()
  })
})
