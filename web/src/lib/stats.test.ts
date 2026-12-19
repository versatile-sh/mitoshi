import { describe, expect, it } from 'vite-plus/test'
import { clamp, mean, median, percentile, sum } from './stats'

describe('stats', () => {
  it('sums and averages, empty lists give 0', () => {
    expect(sum([1, 2, 3])).toBe(6)
    expect(mean([1, 2, 3])).toBe(2)
    expect(mean([])).toBe(0)
  })
  it('takes the lower median of an unsorted list', () => {
    expect(median([5, 1, 3])).toBe(3)
    expect(median([4, 1, 3, 2])).toBe(2)
    expect(median([])).toBe(0)
  })
  it('takes the nearest-rank percentile', () => {
    expect(percentile([1, 2, 3, 4], 50)).toBe(2)
    expect(percentile([1, 2, 3, 4], 95)).toBe(4)
    expect(percentile([], 50)).toBeNull()
  })
  it('clamps into the range', () => {
    expect(clamp(5, 0, 3)).toBe(3)
    expect(clamp(-1, 0, 3)).toBe(0)
    expect(clamp(2, 0, 3)).toBe(2)
  })
})
