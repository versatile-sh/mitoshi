import { describe, expect, it } from 'vite-plus/test'
import { readCompare, writeCompare } from './compare'

describe('readCompare', () => {
  it('is on only for compare=prev', () => {
    expect(readCompare('?compare=prev')).toBe(true)
    expect(readCompare('?compare=1')).toBe(false)
    expect(readCompare('')).toBe(false)
  })
})

describe('writeCompare', () => {
  it('sets and clears the parameter and keeps the rest', () => {
    const q = new URLSearchParams('?range=7d')
    writeCompare(q, true)
    expect(q.get('compare')).toBe('prev')
    expect(q.get('range')).toBe('7d')
    writeCompare(q, false)
    expect(q.has('compare')).toBe(false)
  })
})
