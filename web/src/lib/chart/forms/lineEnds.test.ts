import { describe, expect, it } from 'vite-plus/test'
import { lineEnds, PITCH, spread } from './lineEnds'
import type { Series } from './types'

const line = (key: string, values: (number | null)[]): Series => ({ key, label: key, color: 'red', values })

const startOf = (lead: string | undefined): number[] =>
  /^M([\d.]+),([\d.]+)/
    .exec(lead ?? '')
    ?.slice(1)
    .map(Number) ?? []

describe('spread', () => {
  it('leaves names where they want to be when they have the room', () => {
    expect(spread([100, 10, 50], 20, 0, 200)).toEqual([100, 10, 50])
  })

  it('moves two names that would touch apart by the same distance', () => {
    expect(spread([100, 104], 20, 0, 200)).toEqual([92, 112])
  })

  it('keeps names in the order of their lines and in the plot', () => {
    expect(spread([198, 199, 200, 10], 20, 0, 200)).toEqual([160, 180, 200, 10])
    expect(spread([0, 0, 1], 20, 5, 200)).toEqual([5, 25, 45])
  })

  it('moves a name on when the ones above it were pushed down to it', () => {
    const [a = 0, b = 0, c = 0] = spread([10, 12, 40], 20, 10, 200)
    expect(b - a).toBeGreaterThanOrEqual(20)
    expect(c - b).toBeGreaterThanOrEqual(20)
  })

  it('puts nothing nowhere', () => {
    expect(spread([], 20, 0, 200)).toEqual([])
  })
})

describe('lineEnds', () => {
  const plot = { w: 200, h: 200 }
  const frame = { axis: { from: 0, to: 4 }, size: 1, plot, scale: { top: 10, ticks: [0, 5, 10] } }

  it('starts at the last measured value of a line', () => {
    const [short, long] = lineEnds([line('short', [5, 5, null, null]), line('long', [1, 1, 1, 9])], frame)
    const [x = 0] = startOf(short?.lead)
    const [end = 0, high = 0] = startOf(long?.lead)
    expect(x).toBeLessThan(end)
    expect(high).toBeLessThan(startOf(short?.lead)[1] ?? 0)
  })

  it('gives every name its own place, also when all lines end at the same value', () => {
    const tops = lineEnds(
      ['a', 'b', 'c'].map((key) => line(key, [1, 1, 1, 1])),
      frame,
    ).map((e) => e.top)
    const [a = 0, b = 0, c = 0] = tops
    expect(b - a).toBeGreaterThanOrEqual(PITCH)
    expect(c - b).toBeGreaterThanOrEqual(PITCH)
    expect(c + PITCH).toBeLessThanOrEqual(plot.h)
  })
})
