import { describe, expect, it } from 'vite-plus/test'
import type { RunSource } from './read'
import { sourceHint } from './Sources'

const base: RunSource = {
  repo: 'o/r',
  source: 'webhook',
  lastDelivery: null,
  pollIntervalS: 600,
  callsPerHour: 6,
  rateLimitLow: false,
}

describe('sourceHint', () => {
  it('names the safety poll of a webhook repository', () => {
    const hint = sourceHint(base, Date.parse('2026-12-18T12:00:00Z'))
    expect(hint).toContain('no delivery seen')
    expect(hint).toContain('safety poll every 10 min')
    expect(hint).toContain('about 6 API calls/h')
  })

  it('shows seconds, the pause and the plain poll of a polled repository', () => {
    const hint = sourceHint(
      { ...base, source: 'polling', pollIntervalS: 3, callsPerHour: 1200, rateLimitLow: true },
      Date.parse('2026-12-18T12:00:00Z'),
    )
    expect(hint).toContain(', poll every 3 s')
    expect(hint).toContain('paused near the rate limit')
  })

  it('says when a repository was not polled yet', () => {
    expect(sourceHint({ ...base, source: 'polling', pollIntervalS: 0 }, 0)).toContain('not polling yet')
  })

  it('shows a dash until the first poll cycle reports an interval', () => {
    expect(sourceHint({ ...base, source: 'polling', pollIntervalS: null }, 0)).toContain(', poll —, ')
  })
})
