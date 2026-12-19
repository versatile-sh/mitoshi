import { describe, expect, it } from 'vite-plus/test'
import { DEFAULT_PR_SORT, isTruncatedOpen, sortPrs, toggleSort } from './derive'
import { TRUNCATED_NOTE } from './PrsTable'
import { OPEN_PRS_LIMIT, type PrSummary } from './types'

const pr = (over: Partial<PrSummary>): PrSummary => ({
  repo: 'o/a',
  number: 1,
  title: 't',
  author: 'x',
  branch: 'b',
  base: 'main',
  state: 'open',
  draft: false,
  url: '',
  updated_at: '2026-01-01T00:00:00Z',
  head_sha: '',
  checks: {
    total: 0,
    success: 0,
    failure: 0,
    running: 0,
    queued: 0,
    skipped: 0,
    cancelled: 0,
    state: 'neutral',
    required_failing: [],
  },
  ...over,
})

describe('sortPrs', () => {
  const list = [
    pr({ number: 1, title: 'b', author: 'z', updated_at: '2026-01-02T00:00:00Z' }),
    pr({ number: 2, title: 'A', author: 'y', updated_at: '2026-01-03T00:00:00Z' }),
    pr({ number: 3, title: 'c', author: 'x', updated_at: '2026-01-01T00:00:00Z' }),
  ]

  it('orders by the default newest first', () => {
    expect(sortPrs(list, DEFAULT_PR_SORT).map((p) => p.number)).toEqual([2, 1, 3])
  })

  it('orders titles ignoring case in both directions', () => {
    expect(sortPrs(list, { key: 'title', dir: 'asc' }).map((p) => p.number)).toEqual([2, 1, 3])
    expect(sortPrs(list, { key: 'title', dir: 'desc' }).map((p) => p.number)).toEqual([3, 1, 2])
  })

  it('orders by author', () => {
    expect(sortPrs(list, { key: 'author', dir: 'asc' }).map((p) => p.number)).toEqual([3, 2, 1])
  })
})

describe('toggleSort', () => {
  it('flips the active column and resets a new one to its natural direction', () => {
    expect(toggleSort(DEFAULT_PR_SORT, 'updated')).toEqual({ key: 'updated', dir: 'asc' })
    expect(toggleSort(DEFAULT_PR_SORT, 'title')).toEqual({ key: 'title', dir: 'asc' })
    expect(toggleSort({ key: 'title', dir: 'asc' }, 'number')).toEqual({ key: 'number', dir: 'desc' })
  })
})

describe('truncation note', () => {
  it('flags only a full page of open pull requests', () => {
    expect(isTruncatedOpen(OPEN_PRS_LIMIT - 1)).toBe(false)
    expect(isTruncatedOpen(OPEN_PRS_LIMIT)).toBe(true)
    expect(TRUNCATED_NOTE).toContain(String(OPEN_PRS_LIMIT))
  })
})
