import { describe, expect, it } from 'vite-plus/test'
import { boundLog } from './api'

describe('boundLog', () => {
  it('leaves a small log untouched', () => {
    expect(boundLog('a\nb', 100)).toBe('a\nb')
  })
  it('keeps the tail from a line start and says output was omitted', () => {
    const out = boundLog('one\ntwo\nthree\nfour', 10)
    expect(out.split('\n')[0]).toContain('earlier output omitted')
    expect(out.endsWith('four')).toBe(true)
    expect(out).not.toContain('one')
  })
})
