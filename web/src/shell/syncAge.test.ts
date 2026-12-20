import { describe, expect, it } from 'vite-plus/test'
import type { RepoSync } from '../model/types'
import { syncAgeText, syncedAtOf } from './syncAge'

const row = (repo: string, at: string | null): RepoSync => ({ repo, synced_at: at, syncing: false, stored: 1 })
const T0 = Date.parse('2026-12-20T10:00:00Z')

describe('syncedAtOf', () => {
  const rows = [
    row('o/a', '2026-12-20T09:50:00Z'),
    row('o/b', '2026-12-20T09:58:00Z'),
    row('o/c', null),
  ]

  it('is the oldest sync of every repository without a scope', () => {
    expect(syncedAtOf(rows, null)).toBe(Date.parse('2026-12-20T09:50:00Z'))
  })

  it('narrows to the repository in scope, ignoring case', () => {
    expect(syncedAtOf(rows, 'O/B')).toBe(Date.parse('2026-12-20T09:58:00Z'))
  })

  it('is undefined when nothing in scope was synced', () => {
    expect(syncedAtOf(rows, 'o/c')).toBeUndefined()
    expect(syncedAtOf(undefined, null)).toBeUndefined()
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
