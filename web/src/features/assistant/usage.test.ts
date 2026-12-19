import { describe, expect, it } from 'vite-plus/test'
import { MAX_MESSAGE_BYTES, costLabel, messageBytes, usageLine } from './usage'

describe('costLabel', () => {
  it('shows a cheap turn with four decimals and a dearer one with two', () => {
    expect(costLabel(0)).toBe('$0.00')
    expect(costLabel(1500)).toBe('$0.0015')
    expect(costLabel(2_500_000)).toBe('$2.50')
  })
})

describe('usageLine', () => {
  it('joins the model, the tokens and the cost, and leaves out what is unknown', () => {
    expect(usageLine('m1', { input: 1200, output: 40, cacheRead: 0, costMicroUsd: 1500 })).toBe(
      'm1 · 1.2K in · 40 out · $0.0015',
    )
    expect(usageLine('', null)).toBe('')
    expect(usageLine('m1', null)).toBe('m1')
  })

  it('adds the cached tokens when there are any', () => {
    expect(usageLine('m', { input: 10, output: 5, cacheRead: 3, costMicroUsd: 0 })).toContain('3 cached')
  })
})

describe('messageBytes', () => {
  it('counts bytes of the trimmed text, which is what the server limits', () => {
    expect(messageBytes('  é  ')).toBe(2)
    expect(messageBytes('a'.repeat(MAX_MESSAGE_BYTES))).toBe(MAX_MESSAGE_BYTES)
  })
})
