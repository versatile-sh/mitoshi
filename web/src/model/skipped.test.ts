import { describe, expect, it } from 'vite-plus/test'
import { readSkipped, skippedText } from './skipped'

describe('readSkipped', () => {
  it('keeps the counted reasons and drops the rest', () => {
    expect(readSkipped([{ reason: 'expired', count: 2 }, { reason: 'failed', count: 0 }, 7, null])).toEqual([
      { reason: 'expired', count: 2 },
    ])
  })

  it('reads the answer of an older server as nothing left out', () => {
    expect(readSkipped(undefined)).toEqual([])
    expect(readSkipped(null)).toEqual([])
  })
})

describe('skippedText', () => {
  it('names how many reports were left out for each reason', () => {
    expect(
      skippedText([
        { reason: 'too_large', count: 2 },
        { reason: 'expired', count: 1 },
      ]),
    ).toBe('2 too large, 1 expired')
  })

  it('has words for a reason it does not know', () => {
    expect(skippedText([{ reason: 'constructor', count: 1 }])).toBe('1 not usable')
  })
})
