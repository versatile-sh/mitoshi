import { describe, expect, it } from 'vite-plus/test'
import { crisp, lastIndexWith, stepTarget } from './keys'

describe('stepTarget', () => {
  it('moves one bar left and right and clamps at the ends', () => {
    expect(stepTarget('ArrowLeft', 0, 5)).toBe(0)
    expect(stepTarget('ArrowLeft', 3, 5)).toBe(2)
    expect(stepTarget('ArrowRight', 4, 5)).toBe(4)
    expect(stepTarget('ArrowRight', 1, 5)).toBe(2)
  })

  it('jumps to the first and last bar with Home and End', () => {
    expect(stepTarget('Home', 3, 5)).toBe(0)
    expect(stepTarget('End', 1, 5)).toBe(4)
  })

  it('ignores every other key', () => {
    expect(stepTarget('a', 1, 5)).toBeNull()
  })
})

describe('lastIndexWith', () => {
  it('finds the last bar with data', () => {
    expect(lastIndexWith(4, (i) => i < 2)).toBe(1)
  })

  it('falls back to the last bar when none has data', () => {
    expect(lastIndexWith(4, () => false)).toBe(3)
    expect(lastIndexWith(0, () => false)).toBe(0)
  })
})

describe('crisp', () => {
  it('centres a coordinate on its device pixel', () => {
    expect(crisp(3.2)).toBe(3.5)
    expect(crisp(3.7)).toBe(4.5)
  })
})
