import { describe, expect, it } from 'vite-plus/test'
import type { RepoCardData } from '../../overview/types'
import type { CheckRollup } from '../../prs/types'
import { busiestWithPrs, checksOf } from './openPrs'

const card = (repo: string, open_prs: number, created_at?: string) =>
  ({ repo, open_prs, ...(created_at ? { last_run: { created_at } } : {}) }) as RepoCardData

const checks = (over: Partial<CheckRollup>): CheckRollup => ({
  total: 4,
  success: 4,
  failure: 0,
  running: 0,
  queued: 0,
  skipped: 0,
  cancelled: 0,
  state: 'success',
  required_failing: [],
  ...over,
})

describe('the repositories whose pull requests are read', () => {
  const cards = [
    card('acme/quiet', 0, '2026-12-22T10:00:00Z'),
    card('acme/old', 3, '2026-12-01T10:00:00Z'),
    card('acme/never', 1),
    card('acme/new', 2, '2026-12-21T10:00:00Z'),
  ]

  it('are the ones with open pull requests, the one that ran last first', () => {
    expect(busiestWithPrs(cards, 9)).toEqual(['acme/new', 'acme/old', 'acme/never'])
  })

  it('are no more than a few, so a large fleet costs few requests', () => {
    expect(busiestWithPrs(cards, 2)).toEqual(['acme/new', 'acme/old'])
  })
})

describe('the checks of a pull request in a few words', () => {
  it.each([
    [checks({ total: 0, success: 0 }), 'No checks'],
    [checks({ failure: 2, required_failing: ['test'] }), '1 required failing'],
    [checks({ failure: 2, running: 1 }), '2 failing'],
    [checks({ running: 1, queued: 2 }), '3 to go'],
    [checks({}), 'All passed'],
  ])('say what stops a merge first', (rollup, text) => {
    expect(checksOf(rollup).text).toBe(text)
  })
})
