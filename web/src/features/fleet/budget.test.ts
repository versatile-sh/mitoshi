import { describe, expect, it } from 'vite-plus/test'
import type { RepoSync } from '../../model/types'
import { gapOf, haltLine, haltOf, pausedLine } from './budget'

const sync = (over: Partial<RepoSync>): RepoSync => ({ repo: 'o/r', synced_at: null, syncing: false, stored: 3, ...over })

describe('haltOf', () => {
  it('is null while nothing is held', () => {
    expect(haltOf([sync({}), sync({ syncing: true })])).toBeNull()
    expect(haltOf(undefined)).toBeNull()
  })

  it('is the latest resume time among the repositories held by the budget', () => {
    const got = haltOf([
      sync({ stale: 'budget', paused_until: '2026-12-19T22:30:00Z' }),
      sync({ stale: 'budget', paused_until: '2026-12-19T22:45:00Z' }),
    ])
    expect(got?.kind).toBe('budget')
    expect(got?.until.toISOString()).toBe('2026-12-19T22:45:00.000Z')
  })

  it('lets the GitHub rate limit win over the background share', () => {
    const got = haltOf([
      sync({ stale: 'budget', paused_until: '2026-12-19T22:45:00Z' }),
      sync({ stale: 'rate_limit', paused_until: '2026-12-19T22:30:00Z' }),
    ])
    expect(got?.kind).toBe('rate_limit')
  })
})

describe('haltLine', () => {
  it('says the background refresh paused, that opened pages stay live, and when it resumes', () => {
    const line = haltLine({ kind: 'budget', until: new Date('2026-12-19T22:30:00Z') })
    expect(line).toMatch(/Background refresh paused/)
    expect(line).toMatch(/resumes at \d\d:\d\d/)
    expect(line).toMatch(/still load live/)
  })

  it('names the GitHub rate limit when GitHub refused', () => {
    expect(haltLine({ kind: 'rate_limit', until: new Date('2026-12-19T22:30:00Z') })).toMatch(
      /^GitHub rate limit reached\. Mitoshi resumes at \d\d:\d\d/,
    )
  })
})

describe('pausedLine', () => {
  it('names the resume time', () => {
    expect(pausedLine({ kind: 'budget', until: new Date('2026-12-19T22:30:00Z') })).toMatch(/until \d\d:\d\d\./)
  })
})

describe('gapOf', () => {
  it('says not fetched, with the resume time, when a held repository was never synced', () => {
    const gap = gapOf([sync({ stale: 'budget', paused_until: '2026-12-19T22:30:00Z', stored: 0 })])
    expect(gap?.title).toBe('Not fetched yet')
    expect(gap?.why).toMatch(/paused by the GitHub budget until \d\d:\d\d/)
  })

  it('says the first sync is running while a repository has not been listed yet', () => {
    expect(gapOf([sync({ syncing: true, stored: 0 })])?.why).toMatch(/still running/)
  })

  it('is null when the data was fetched, so an empty list is honest', () => {
    expect(gapOf([sync({ synced_at: '2026-12-19T20:00:00Z', stored: 0 })])).toBeNull()
    expect(gapOf([sync({ stale: 'budget', paused_until: '2026-12-19T22:30:00Z', synced_at: '2026-12-19T20:00:00Z' })])).toBeNull()
  })
})
