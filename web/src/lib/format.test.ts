import { describe, expect, it } from 'vite-plus/test'
import { bytes, duration, metric, signedDuration } from './format'

describe('duration', () => {
  it('formats seconds, minutes and hours', () => {
    expect(duration(42)).toBe('42s')
    expect(duration(822)).toBe('13m 42s')
    expect(duration(3725)).toBe('1h 02m')
  })
  it('shows a dash when unknown', () => {
    expect(duration(null)).toBe('–')
  })
})

describe('signedDuration', () => {
  it('marks the direction', () => {
    expect(signedDuration(12)).toBe('+12s')
    expect(signedDuration(-75)).toBe('−1m 15s')
  })
})

describe('bytes', () => {
  it('scales by 1024', () => {
    expect(bytes(16 * 1024 ** 3)).toBe('16 GB')
    expect(bytes(-1)).toBe('–')
  })
})

describe('metric', () => {
  it('renders by unit', () => {
    expect(metric({ v: 2.7, u: 'ratio' })).toBe('2.70×')
    expect(metric({ v: 3.39, u: 'usd' })).toBe('$3.39')
  })
})
