import { describe, expect, it } from 'vite-plus/test'
import { pickOf, shortKey } from './pick'

const keyOf = (s: string): string => s

describe('shortKey', () => {
  it('is short, the same every time and different for a near text', () => {
    expect(shortKey('TestRefund/closes')).toBe(shortKey('TestRefund/closes'))
    expect(shortKey('TestRefund/closes')).not.toBe(shortKey('TestRefund/close'))
    expect(shortKey('x'.repeat(5000))).toMatch(/^[a-z0-9]{1,7}$/)
  })
})

describe('pickOf', () => {
  it('opens what the address asks for', () => {
    expect(pickOf(['a', 'b', 'c'], keyOf, 'c', 'b')).toBe('c')
  })

  it('keeps the open row while newer ones arrive above it', () => {
    expect(pickOf(['new', 'a', 'b'], keyOf, null, 'a')).toBe('a')
  })

  it('falls back to the first row when a filter takes the open one away', () => {
    expect(pickOf(['b', 'c'], keyOf, 'a', 'a')).toBe('b')
    expect(pickOf([], keyOf, 'a', 'a')).toBeUndefined()
  })
})
