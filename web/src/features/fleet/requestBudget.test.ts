import { describe, expect, it } from 'vite-plus/test'
import { budgetLevel, NO_LIMIT, readRequestBudget, spentElsewhere, type RequestBudget } from './requestBudget'

const body = {
  rate: { limit: 5000, remaining: 4212, reset: '2026-12-22T21:42:00Z' },
  share: { percent: 10, limit: 500, spent: 37 },
}
const budget = (remaining: number): RequestBudget => ({
  limit: 5000,
  remaining,
  resetAt: '2026-12-22T21:42:00Z',
  share: { percent: 10, limit: 500, spent: 37 },
})

describe('readRequestBudget', () => {
  it('reads the limit of the credential and the share of Mitoshi', () => {
    expect(readRequestBudget(body)).toEqual(budget(4212))
  })

  it('says that a GitHub counts no requests', () => {
    expect(readRequestBudget({ rate: null, share: null, no_limit: true })).toBe(NO_LIMIT)
  })

  it('has nothing to show without a credential or while the limit is not known', () => {
    for (const none of [
      null,
      {},
      { rate: null, share: null },
      { rate: { limit: 0, remaining: 0, reset: '' } },
    ])
      expect(readRequestBudget(none)).toBeNull()
  })

  it('never shows more than the limit', () => {
    expect(readRequestBudget({ ...body, rate: { ...body.rate, remaining: 9000 } })).toEqual(budget(5000))
  })
})

describe('budgetLevel', () => {
  it('warns under a fifth of the limit and says when nothing is left', () => {
    expect(budgetLevel(budget(1000))).toBe('fine')
    expect(budgetLevel(budget(999))).toBe('low')
    expect(budgetLevel(budget(0))).toBe('out')
  })
})

describe('spentElsewhere', () => {
  it('is what the limit lost and Mitoshi did not send', () => {
    expect(spentElsewhere(budget(4212))).toBe(751)
    expect(spentElsewhere(budget(4990))).toBe(0)
  })
})
