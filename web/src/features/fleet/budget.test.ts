import { describe, expect, it } from 'vite-plus/test'
import type { RepoSync } from '../../model/types'
import { pausedLine, pausedUntil } from './budget'

const sync = (over: Partial<RepoSync>): RepoSync => ({ repo: 'o/r', synced_at: null, syncing: false, stored: 3, ...over })

describe('pausedUntil', () => {
  it('is null while nothing is paused', () => {
    expect(pausedUntil([sync({}), sync({ syncing: true })])).toBeNull()
    expect(pausedUntil(undefined)).toBeNull()
  })

  it('is the latest resume time among the paused repositories', () => {
    const got = pausedUntil([
      sync({ stale: 'budget', paused_until: '2026-12-19T22:30:00Z' }),
      sync({ stale: 'budget', paused_until: '2026-12-19T22:45:00Z' }),
    ])
    expect(got?.toISOString()).toBe('2026-12-19T22:45:00.000Z')
  })
})

describe('pausedLine', () => {
  it('names the quota and the resume time', () => {
    expect(pausedLine(new Date('2026-12-19T22:30:00Z'))).toMatch(
      /^Paused to protect your GitHub quota until \d\d:\d\d\./,
    )
  })
})
