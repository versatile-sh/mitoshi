import { describe, expect, it } from 'vite-plus/test'
import type { Trend } from '../../model/types'
import { isSlower, usualOf } from './usual'

const trend = (over: Partial<Trend>): Trend => ({
  n: 4,
  p50_s: 1040,
  p90_s: 1100,
  delta_s: 0,
  delta_pct: 0,
  verdict: 'same',
  ...over,
})

describe('what something took before', () => {
  it('is what it usually takes when there is more than one earlier run', () => {
    expect(usualOf(trend({}))).toBe('usually 17m\u00a020s')
  })

  it('is what it took last time when there is only one', () => {
    expect(usualOf(trend({ n: 1 }))).toBe('last time 17m\u00a020s')
  })

  it('is nothing without an earlier run', () => {
    expect(usualOf(trend({ n: 0, p50_s: 0 }))).toBeNull()
    expect(usualOf(undefined)).toBeNull()
  })
})

describe('isSlower', () => {
  it('needs a verdict, not only a larger figure', () => {
    expect(isSlower(trend({ verdict: 'worse', delta_pct: 40 }))).toBe(true)
    expect(isSlower(trend({ verdict: 'unknown', delta_pct: 40 }))).toBe(false)
    expect(isSlower(undefined)).toBe(false)
  })
})
