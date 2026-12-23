import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import cases from './duration.cases.json'
import {
  ago,
  approx,
  bytes,
  compactDuration,
  count,
  duration,
  hhmm,
  metric,
  microUsd,
  plural,
  relative,
  relativeShort,
  signedDuration,
  span,
  until,
} from './format'
import { resetPrefs, setPref } from './prefs'

describe('duration', () => {
  it('writes every case as the server does', () => {
    expect(cases.map(([seconds]) => duration(Number(seconds)))).toEqual(cases.map(([, said]) => said))
  })
  it('shows a dash when unknown', () => {
    expect(duration(null)).toBe('–')
  })
})

describe('span', () => {
  it('counts days and hours from two days on', () => {
    expect(span(80 * 3600)).toBe('3d 8h')
    expect(span(47.6 * 3600 + 86_400)).toBe('3d 0h')
  })
  it('is a duration before that', () => {
    expect(span(90)).toBe('1m 30s')
    expect(span(47 * 3600)).toBe('47h 00m')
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
  it('separates the thousands, as every other count does', () => {
    expect(plural(999, 'job')).toBe('999 jobs')
    expect(plural(2435, 'job')).toBe('2,435 jobs')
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

describe('relativeShort', () => {
  const now = Date.parse('2026-01-10T12:00:00Z')
  const at = (secondsAgo: number): string => new Date(now - secondsAgo * 1000).toISOString()
  it('keeps one unit in at most three characters', () => {
    expect(relativeShort(at(10), now)).toBe('now')
    expect(relativeShort(at(60), now)).toBe('1m')
    expect(relativeShort(at(59 * 60), now)).toBe('59m')
    expect(relativeShort(at(3600), now)).toBe('1h')
    expect(relativeShort(at(23 * 3600), now)).toBe('23h')
    expect(relativeShort(at(2 * 86400), now)).toBe('2d')
  })
  it('rounds like relative so the two never disagree', () => {
    expect(relativeShort(at(5400), now)).toBe('2h')
    expect(relative(at(5400), now)).toBe('2 h ago')
  })
  it('treats a future or unreadable instant as now', () => {
    expect(relativeShort(at(-30), now)).toBe('now')
    expect(relativeShort('not a date', now)).toBe('now')
  })
})

describe('until', () => {
  const now = Date.parse('2026-12-20T12:00:00Z')

  it('says expired once the instant has passed', () => {
    expect(until('2026-12-20T11:59:00Z', now)).toBe('expired')
    expect(until('2026-12-20T12:00:00Z', now)).toBe('expired')
  })

  it('counts minutes, hours and days ahead', () => {
    expect(until('2026-12-20T12:30:00Z', now)).toBe('in 30 min')
    expect(until('2026-12-20T15:00:00Z', now)).toBe('in 3 h')
    expect(until('2026-12-23T12:00:00Z', now)).toBe('in 3 d')
  })
})

describe('count', () => {
  it('sets the thousands apart', () => {
    expect([0, 999, 1204, 1_250_000].map(count)).toEqual(['0', '999', '1,204', '1,250,000'])
  })

  it('stands in every count that has a noun', () => {
    expect([plural(1, 'run'), plural(98_679, 'run'), plural(2000, 'repository', 'repositories')]).toEqual([
      '1 run',
      '98,679 runs',
      '2,000 repositories',
    ])
  })
})

describe('hhmm', () => {
  beforeEach(() => {
    const kept = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => void kept.set(key, value),
      removeItem: (key: string) => void kept.delete(key),
    })
  })

  afterEach(() => {
    resetPrefs(['timezone'])
    vi.unstubAllGlobals()
  })

  it('is the time of day in the time zone that was chosen', () => {
    const at = new Date('2026-12-18T14:05:00Z')
    setPref('timezone', 'Asia/Tokyo')
    expect(hhmm(at)).toBe('23:05')
    setPref('timezone', 'UTC')
    expect(hhmm(at)).toBe('14:05')
  })
})
