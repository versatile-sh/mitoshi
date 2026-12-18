import { describe, expect, it } from 'vite-plus/test'
import { mapLimit } from './mapLimit'

describe('mapLimit', () => {
  it('keeps the input order and never exceeds the limit', async () => {
    let active = 0
    let peak = 0
    const out = await mapLimit([1, 2, 3, 4, 5, 6, 7], 3, async (n) => {
      active += 1
      peak = Math.max(peak, active)
      await new Promise((r) => setTimeout(r, 5))
      active -= 1
      return n * 2
    })
    expect(out).toEqual([2, 4, 6, 8, 10, 12, 14])
    expect(peak).toBeLessThanOrEqual(3)
  })
  it('returns an empty list for no items', async () => {
    expect(await mapLimit([], 4, async (n: number) => n)).toEqual([])
  })
})
