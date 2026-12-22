import { describe, expect, it } from 'vite-plus/test'
import { isSwap, wayOf } from './crossfade'

describe('wayOf', () => {
  const order = ['a', 'b', 'c']

  it('goes forward and back along the order', () => {
    expect(wayOf('a', 'c', order)).toBe(1)
    expect(wayOf('c', 'b', order)).toBe(-1)
  })

  it('goes nowhere without a place in an order', () => {
    expect(wayOf('a', 'z', order)).toBe(0)
    expect(wayOf('a', 'b', undefined)).toBe(0)
  })
})

describe('isSwap', () => {
  it('sees other content in the same box', () => {
    expect(isSwap(0, 12, 1)).toBe(true)
    expect(isSwap(1, 40, 40)).toBe(true)
  })

  it('sees a few blocks that came or went beside others', () => {
    expect(isSwap(5, 1, 0)).toBe(true)
    expect(isSwap(5, 0, 2)).toBe(true)
  })

  it('leaves a long list that got shorter or longer alone', () => {
    expect(isSwap(30, 12, 0)).toBe(false)
    expect(isSwap(30, 0, 9)).toBe(false)
  })

  it('sees nothing where nothing changed', () => {
    expect(isSwap(3, 0, 0)).toBe(false)
  })
})
