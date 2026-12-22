import { describe, expect, it } from 'vite-plus/test'
import { rangeOf } from './nearRows'

const even = (row: number) => row * 24

describe('the rows near the screen', () => {
  it('are those on it and a block on each side', () => {
    expect(rangeOf(2400, 3120, 300, even)).toEqual({ first: 80, last: 160 })
  })

  it('start with the first and hold every row of a short list', () => {
    const { first, last } = rangeOf(-160, 740, 20, even)
    expect(first).toBe(0)
    expect(last).toBeGreaterThanOrEqual(20)
  })

  it('stay the same while the scroll is short', () => {
    expect(rangeOf(2410, 3130, 300, even)).toEqual(rangeOf(2500, 3220, 300, even))
  })

  it('count rows of different heights where they are', () => {
    const tops = [0, 268, 292, 316]
    expect(rangeOf(280, 300, 4, (row) => tops[row] ?? 0)).toEqual({ first: 0, last: 32 })
  })
})
