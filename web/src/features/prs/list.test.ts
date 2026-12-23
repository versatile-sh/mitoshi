import { describe, expect, it } from 'vite-plus/test'
import {
  authorsOf,
  isPrFiltered,
  LATEST_FIRST,
  listedPrs,
  noPrFilter,
  oldestOf,
  readPrFilter,
  sortPrs,
  toggleSort,
  writePrFilter,
  type PrFilter,
} from './list'
import { prSummary } from './testData'
import type { PrSummary } from './types'

const checks = prSummary().checks

const passed: Partial<PrSummary> = {
  checks: { ...checks, total: 3, success: 3, state: 'success' },
  review_decision: 'REVIEW_REQUIRED',
}

const red: Partial<PrSummary> = {
  checks: { ...checks, total: 3, success: 2, failure: 1, state: 'failure' },
  review_decision: 'REVIEW_REQUIRED',
}

const one = prSummary({
  number: 1,
  repo: 'o/b',
  author: 'zoe',
  updated_at: '2026-12-02T00:00:00Z',
  ...passed,
})
const two = prSummary({ number: 2, repo: 'o/a', author: 'Amy', updated_at: '2026-12-03T00:00:00Z', ...red })
const three = prSummary({
  number: 3,
  repo: 'o/a',
  author: 'amy',
  updated_at: '2026-12-01T00:00:00Z',
  ...passed,
})
const all = [one, two, three]

const numbers = (prs: readonly PrSummary[]): number[] => prs.map((p) => p.number)

const filter = (over: Partial<PrFilter>): PrFilter => ({ ...noPrFilter, sort: LATEST_FIRST, ...over })

describe('the order of the list', () => {
  it('starts with what changed last', () => {
    expect(numbers(sortPrs(all, LATEST_FIRST))).toEqual([2, 1, 3])
  })

  it('puts what needs a fix first, and among equals what changed last', () => {
    expect(numbers(sortPrs(all, { key: 'needs', dir: 'asc' }))).toEqual([2, 1, 3])
    expect(numbers(sortPrs(all, { key: 'repo', dir: 'asc' }))).toEqual([2, 3, 1])
  })

  it('keeps one with an unreadable date last without breaking the order', () => {
    const odd = prSummary({ number: 4, updated_at: 'not a date' })
    expect(numbers(sortPrs([odd, ...all], LATEST_FIRST))).toEqual([2, 1, 3, 4])
  })

  it('turns around on the active column and starts another in its natural direction', () => {
    expect(toggleSort(LATEST_FIRST, 'updated')).toEqual({ key: 'updated', dir: 'asc' })
    expect(toggleSort({ key: 'updated', dir: 'asc' }, 'needs')).toEqual({ key: 'needs', dir: 'asc' })
    expect(toggleSort({ key: 'needs', dir: 'asc' }, 'updated')).toEqual(LATEST_FIRST)
  })
})

describe('the filters of the list', () => {
  it('keep what fits all of them', () => {
    expect(numbers(listedPrs(all, filter({ needs: ['review'] })))).toEqual([1, 3])
    expect(numbers(listedPrs(all, filter({ needs: ['review', 'fix'], authors: ['zoe'] })))).toEqual([1])
    expect(listedPrs(all, filter({ search: 'nothing like it' }))).toEqual([])
  })

  it('are the same after a trip through the address, and leave no trace when they are off', () => {
    const query = new URLSearchParams('range=7d')
    const picked = filter({
      needs: ['fix', 'merge'],
      authors: ['amy', 'zoe'],
      search: 'shard',
      sort: { key: 'opened', dir: 'desc' },
    })
    writePrFilter(query, picked)
    expect(query.toString()).toBe('range=7d&needs=fix%2Cmerge&author=amy%2Czoe&q=shard&sort=opened.desc')
    expect(readPrFilter(query)).toEqual(picked)
    writePrFilter(query, filter({}))
    expect(query.toString()).toBe('range=7d')
  })

  it('ignore what the address does not mean', () => {
    expect(readPrFilter(new URLSearchParams('needs=nope,review&sort=title.up'))).toEqual(
      filter({ needs: ['review'] }),
    )
  })

  it('count as on for a state, an author or a text, but not for an order', () => {
    expect(isPrFiltered(filter({ sort: { key: 'repo', dir: 'asc' } }))).toBe(false)
    expect(isPrFiltered(filter({ search: '  ' }))).toBe(false)
    expect(isPrFiltered(filter({ authors: ['amy'] }))).toBe(true)
  })
})

describe('who and since when', () => {
  it('names each author once, in the order of the alphabet whatever their case', () => {
    expect(authorsOf([one, { ...two, author: 'Bob' }, three, one])).toEqual(['amy', 'Bob', 'zoe'])
  })

  it('finds the one that was opened first among those whose day is known', () => {
    const early = { ...one, created_at: '2026-11-01T00:00:00Z' }
    const late = { ...two, created_at: '2026-11-20T00:00:00Z' }
    expect(oldestOf([late, three, early])?.number).toBe(1)
    expect(oldestOf([three])).toBeUndefined()
  })
})
