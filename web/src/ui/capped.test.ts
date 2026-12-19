import { describe, expect, it } from 'vite-plus/test'
import { LIST_ROWS, capped } from './capped'

describe('capped', () => {
  it('keeps the first rows and counts the ones it leaves out', () => {
    const out = capped([1, 2, 3, 4, 5, 6, 7, 8], 6)
    expect(out.rows).toEqual([1, 2, 3, 4, 5, 6])
    expect(out.hidden).toBe(2)
  })

  it('leaves a short list whole', () => {
    expect(capped([1, 2], 6)).toEqual({ rows: [1, 2], hidden: 0 })
    expect(capped([], 6)).toEqual({ rows: [], hidden: 0 })
  })

  it('defaults to the rows of a list panel', () => {
    expect(capped(Array.from({ length: 10 }, (_, i) => i)).rows).toHaveLength(LIST_ROWS)
  })

  it('never takes a negative or fractional limit', () => {
    expect(capped([1, 2, 3], -2)).toEqual({ rows: [], hidden: 3 })
    expect(capped([1, 2, 3], 1.9)).toEqual({ rows: [1], hidden: 2 })
  })
})
