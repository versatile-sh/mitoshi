import { describe, expect, it } from 'vite-plus/test'
import type { RunSource } from './read'
import { sourceHint } from './Sources'

const base: RunSource = {
  repo: 'o/r',
  source: 'webhook',
  state: 'webhook',
  lastDelivery: null,
  pollIntervalS: 600,
  callsPerHour: 6,
  billedPerHour: 6,
  conditionalPerHour: 0,
  cacheHitsPerHour: 0,
  rateLimitLow: false,
}

describe('sourceHint', () => {
  it('names the safety poll of a webhook repository', () => {
    const hint = sourceHint(base, Date.parse('2026-12-18T12:00:00Z'))
    expect(hint).toContain('no delivery seen')
    expect(hint).toContain('safety poll every 10 min')
    expect(hint).toContain('6 billed calls/h')
  })

  it('shows seconds, the pause and the plain poll of a polled repository', () => {
    const hint = sourceHint(
      {
        ...base,
        source: 'polling',
        state: 'active',
        pollIntervalS: 3,
        callsPerHour: 1200,
        rateLimitLow: true,
      },
      Date.parse('2026-12-18T12:00:00Z'),
    )
    expect(hint).toContain(', poll every 3 s')
    expect(hint).toContain('paused near the rate limit')
  })

  it('splits billed from free conditional reads', () => {
    expect(sourceHint({ ...base, billedPerHour: 2, conditionalPerHour: 300 }, 0)).toContain(
      '2 billed calls/h, 300 free conditional/h',
    )
  })

  it('adds the cache hits when the store served reads', () => {
    expect(sourceHint({ ...base, cacheHitsPerHour: 40 }, 0)).toContain('40 from the store/h')
  })

  it('says when a repository was not polled yet', () => {
    expect(sourceHint({ ...base, source: 'polling', state: 'active', pollIntervalS: 0 }, 0)).toContain(
      'not polling yet',
    )
  })

  it('shows a dash until the first poll cycle reports an interval', () => {
    expect(sourceHint({ ...base, source: 'polling', state: 'active', pollIntervalS: null }, 0)).toContain(
      ', poll —, ',
    )
  })

  it('says an idle repository wakes on a push and costs nothing', () => {
    const hint = sourceHint(
      { ...base, source: 'polling', state: 'idle', pollIntervalS: null, billedPerHour: 0 },
      0,
    )
    expect(hint).toContain('wakes on push')
    expect(hint).toContain('0 billed calls/h')
  })

  it('says a repository without workflows is not followed', () => {
    expect(sourceHint({ ...base, source: 'polling', state: 'no-actions', pollIntervalS: null }, 0)).toContain(
      'no workflows',
    )
  })
})
