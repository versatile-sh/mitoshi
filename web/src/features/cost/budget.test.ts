import { describe, expect, it } from 'vite-plus/test'
import { draftOfBudget, putOfBudget, readBudgetDoc } from './budget'

const doc = readBudgetDoc({
  version: 7,
  prices: {
    hosted: [{ os: 'linux', micros: 8000 }],
    future_field: { kept: true },
    budget: { monthly_micros: 360_000_000, repositories: { 'o/b': 90_500_000, 'o/a': 1_000_000, 'o/z': 0 } },
  },
})

describe('the draft of a budget', () => {
  it('shows amounts in dollars by name and leaves out what has none', () => {
    expect(draftOfBudget(doc)).toEqual({
      monthly: '360',
      repositories: [
        { repo: 'o/a', amount: '1' },
        { repo: 'o/b', amount: '90.5' },
      ],
    })
    expect(draftOfBudget(readBudgetDoc({}))).toEqual({ monthly: '', repositories: [] })
  })
})

describe('putOfBudget', () => {
  it('changes the budget and nothing else in the price table', () => {
    const { put } = putOfBudget(doc, { monthly: '400.25', repositories: [{ repo: 'o/a', amount: '2' }] })
    expect(put).toEqual({
      version: 7,
      prices: {
        hosted: [{ os: 'linux', micros: 8000 }],
        future_field: { kept: true },
        budget: { monthly_micros: 400_250_000, repositories: { 'o/a': 2_000_000 } },
      },
    })
  })
  it('takes an empty amount as no budget', () => {
    const { put } = putOfBudget(doc, { monthly: ' ', repositories: [{ repo: 'o/a', amount: '' }] })
    expect(put?.prices.budget).toEqual({ monthly_micros: 0, repositories: {} })
  })
  it('names every field whose amount is not one', () => {
    for (const bad of ['-1', '1e6', 'abc', '1,5,0', '12345678', '1.2.3'])
      expect(putOfBudget(doc, { monthly: bad, repositories: [{ repo: 'o/a', amount: bad }] })).toEqual({
        put: null,
        errors: ['', 'o/a'],
      })
  })
})
