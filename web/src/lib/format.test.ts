import { describe, expect, it } from 'vite-plus/test'
import {
  ago,
  approx,
  bytes,
  compactDuration,
  duration,
  metric,
  microUsd,
  plural,
  signedDuration,
} from './format'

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

describe('plural', () => {
  it('chooses the noun by count', () => {
    expect(plural(1, 'run')).toBe('1 run')
    expect(plural(0, 'run')).toBe('0 runs')
    expect(plural(2, 'repository', 'repositories')).toBe('2 repositories')
  })
})

describe('approx', () => {
  it('moves from seconds to minutes to hours', () => {
    expect(approx(40)).toBe('40 s')
    expect(approx(517)).toBe('9 min')
    expect(approx(7200)).toBe('2.0 h')
  })
})

describe('compactDuration', () => {
  it('keeps one unit', () => {
    expect(compactDuration(42)).toBe('42s')
    expect(compactDuration(125)).toBe('2m')
    expect(compactDuration(-3)).toBe('0s')
  })
})

describe('microUsd', () => {
  it('keeps a cheap amount visible', () => {
    expect(microUsd(0)).toBe('$0.00')
    expect(microUsd(1500)).toBe('$0.0015')
    expect(microUsd(2_500_000)).toBe('$2.50')
  })
})

describe('ago', () => {
  const now = Date.parse('2026-01-01T01:00:00Z')
  it('reads an instant or falls back', () => {
    expect(ago(null, now)).toBe('never')
    expect(ago(undefined, now, '–')).toBe('–')
    expect(ago('2026-01-01T00:00:00Z', now)).toBe('1 h ago')
  })
})
