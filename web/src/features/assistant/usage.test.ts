import { describe, expect, it } from 'vite-plus/test'
import { MAX_MESSAGE_BYTES, answeredBy, costLabel, messageBytes, tokensLine, tooLong } from './usage'

const usage = { input: 1200, output: 40, cacheRead: 0, costMicroUsd: 1500 }

describe('costLabel', () => {
  it('shows a cheap turn with four decimals and a dearer one with two', () => {
    expect(costLabel(0)).toBe('$0.00')
    expect(costLabel(1500)).toBe('$0.0015')
    expect(costLabel(2_500_000)).toBe('$2.50')
  })
})

describe('answeredBy', () => {
  it('names the model and the cost, and leaves out what is unknown', () => {
    expect(answeredBy('m1', usage)).toBe('Answered by m1 for $0.0015')
    expect(answeredBy('m1', null)).toBe('Answered by m1')
    expect(answeredBy('', usage)).toBe('This answer cost $0.0015')
    expect(answeredBy('', null)).toBe('')
  })
})

describe('tokensLine', () => {
  it('says what was read and written, and what came from the cache when anything did', () => {
    expect(tokensLine(usage)).toBe('Tokens: 1.2K read, 40 written')
    expect(tokensLine({ ...usage, cacheRead: 3 })).toBe('Tokens: 1.2K read and 3 from the cache, 40 written')
  })
})

describe('messageBytes', () => {
  it('counts bytes of the trimmed text, which is what the server limits', () => {
    expect(messageBytes('  é  ')).toBe(2)
    expect(messageBytes('a'.repeat(MAX_MESSAGE_BYTES))).toBe(MAX_MESSAGE_BYTES)
  })
})

describe('tooLong', () => {
  it('is quiet up to the limit and then says how much has to go', () => {
    expect(tooLong('a'.repeat(MAX_MESSAGE_BYTES))).toBe('')
    expect(tooLong('a'.repeat(MAX_MESSAGE_BYTES + 1))).toMatch(/about 1 character\./)
    expect(tooLong('a'.repeat(MAX_MESSAGE_BYTES + 12))).toMatch(/about 12 characters\./)
  })
})
