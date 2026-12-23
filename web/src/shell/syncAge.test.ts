import { describe, expect, it } from 'vite-plus/test'
import type { RepoSync } from '../model/types'
import { checkedAtOf, syncAgeText, syncedAtOf } from './syncAge'

const row = (repo: string, at: string | null): RepoSync => ({
  repo,
  synced_at: at,
  syncing: false,
  stored: 1,
})
const T0 = Date.parse('2026-12-20T10:00:00Z')

describe('syncedAtOf', () => {
  const rows = [row('o/a', '2026-12-20T09:50:00Z'), row('o/b', '2026-12-20T09:58:00Z'), row('o/c', null)]

  it('is the oldest sync of every repository on a page held to none', () => {
    expect(syncedAtOf(rows, [])).toBe(Date.parse('2026-12-20T09:50:00Z'))
  })

  it('is the oldest of those a page is held to, ignoring case', () => {
    expect(syncedAtOf(rows, ['O/B'])).toBe(Date.parse('2026-12-20T09:58:00Z'))
    expect(syncedAtOf(rows, ['o/a', 'o/b'])).toBe(Date.parse('2026-12-20T09:50:00Z'))
  })

  it('is undefined when nothing in view was synced', () => {
    expect(syncedAtOf(rows, ['o/c'])).toBeUndefined()
    expect(syncedAtOf(undefined, [])).toBeUndefined()
  })
})

describe('checkedAtOf', () => {
  const rows = [row('o/a', '2026-12-20T09:50:00Z')]
  const synced = Date.parse('2026-12-20T09:50:00Z')

  it('is the look of the open run or pull request when it came after the list', () => {
    expect(checkedAtOf(rows, ['o/a'], { repo: 'o/a', at: T0 })).toBe(T0)
    expect(checkedAtOf([], ['o/a'], { repo: 'o/a', at: T0 })).toBe(T0)
  })

  it('stays with the list without a later look at the same repository', () => {
    expect(checkedAtOf(rows, ['o/a'], { repo: 'o/a', at: synced - 1 })).toBe(synced)
    expect(checkedAtOf(rows, ['o/a'], { repo: 'o/b', at: T0 })).toBe(synced)
    expect(checkedAtOf(rows, [], { repo: 'o/a', at: T0 })).toBe(synced)
    expect(checkedAtOf(rows, ['o/a'], null)).toBe(synced)
  })

  it('stays with the list on a page of several, of which only one was looked at', () => {
    expect(checkedAtOf(rows, ['o/a', 'o/b'], { repo: 'o/a', at: T0 })).toBe(synced)
  })
})

describe('syncAgeText', () => {
  it('says how long ago the data was read from GitHub', () => {
    expect(syncAgeText(T0 - 12 * 60_000, T0)).toBe('Synced 12m ago')
    expect(syncAgeText(T0 - 3 * 3_600_000, T0)).toBe('Synced 3h ago')
  })

  it('says now for a fresh sync and a plain line when there is none', () => {
    expect(syncAgeText(T0 - 5000, T0)).toBe('Synced now')
    expect(syncAgeText(undefined, T0)).toBe('Not synced yet')
  })
})
