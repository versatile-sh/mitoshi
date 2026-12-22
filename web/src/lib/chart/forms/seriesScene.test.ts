import { describe, expect, it } from 'vite-plus/test'
import { BAND, bucketsOf, columnWidth, scaleOf, sceneOf, zeroBuckets, type SceneInput } from './seriesScene'
import type { Series } from './types'

const HOUR = 3_600_000
const axis = { from: 0, to: 4 * HOUR }
const plot = { w: 416, h: 218 }
const none: ReadonlySet<string> = new Set()

const ok: Series = { key: 'ok', label: 'Passed', color: 'green', values: [4, 8, null, 0] }
const bad: Series = { key: 'bad', label: 'Failed', color: 'red', values: [2, 0, null, 0] }

const input = (over: Partial<SceneInput> = {}): SceneInput => ({
  axis,
  size: HOUR,
  series: [ok, bad],
  form: 'stack',
  kind: 'count',
  off: none,
  ...over,
})

const layout = (over: Partial<SceneInput> = {}) => {
  const i = input(over)
  return sceneOf(i, bucketsOf(i.axis, i.size, i.series), plot, scaleOf(i))
}

describe('bucketsOf', () => {
  it('cuts the axis into buckets of the given size', () => {
    expect(bucketsOf(axis, HOUR, [])).toHaveLength(4)
    expect(bucketsOf(axis, HOUR, [])[3]).toEqual({ start: 3 * HOUR, end: 4 * HOUR })
  })
})

describe('scaleOf', () => {
  it('measures a stack by its totals and other forms by their largest value', () => {
    expect(
      scaleOf(
        input({
          series: [
            { ...ok, values: [9] },
            { ...bad, values: [9] },
          ],
        }),
      ).top,
    ).toBe(20)
    expect(
      scaleOf(
        input({
          form: 'bars',
          series: [
            { ...ok, values: [9] },
            { ...bad, values: [9] },
          ],
        }),
      ).top,
    ).toBe(10)
  })

  it('makes room for the band and for the limit', () => {
    expect(scaleOf(input({ form: 'line', limit: { value: 38, label: 'Budget' } })).top).toBe(40)
    expect(scaleOf(input({ form: 'line', band: { label: 'p95', low: [1], high: [77] } })).top).toBe(80)
  })

  it('keeps a tiny value small when the axis has a floor', () => {
    const tiny = [{ ...ok, values: [0.5] }]
    expect(scaleOf(input({ form: 'bars', kind: 'percent', series: tiny, floor: 10 })).top).toBe(10)
    expect(scaleOf(input({ form: 'bars', kind: 'percent', series: tiny })).top).toBeLessThan(10)
  })

  it('does not stack the values of the period before on the ones of this one', () => {
    const before = { ...bad, before: true, values: [9] }
    expect(scaleOf(input({ series: [{ ...ok, values: [9] }, before] })).top).toBe(10)
  })

  it('forgets a series and a band that are switched off', () => {
    const band = { label: 'p95', low: [1], high: [77] }
    expect(scaleOf(input({ form: 'line', band, off: new Set(['ok', BAND]) })).top).toBe(2)
  })
})

describe('sceneOf', () => {
  it('leaves a gap where nothing was measured', () => {
    expect(layout().layers[0]?.t).toEqual([0, HOUR, 3 * HOUR])
  })

  it('stacks a segment on the one below with a gap of the surface between them', () => {
    const [first, second] = layout().layers
    expect(first?.lo[0]).toBe(210)
    expect(second?.lo[0]).toBe((first?.hi[0] ?? 0) - 2)
  })

  it('rounds only the segment on top', () => {
    const [first, second] = layout().layers
    expect(first?.cap).toEqual([false, true, false])
    expect(second?.cap?.[0]).toBe(true)
  })

  it('still shows one failure among hundreds', () => {
    const [, second] = layout({
      series: [
        { ...ok, values: [900] },
        { ...bad, values: [1] },
      ],
    }).layers
    expect((second?.lo[0] ?? 0) - (second?.hi[0] ?? 0)).toBe(2)
  })

  it('lays a series that is switched off flat on the baseline', () => {
    const [first] = layout({ off: new Set(['ok']) }).layers
    expect(first?.hi).toEqual([210, 210, 210])
  })

  it('sets the bars of several series side by side', () => {
    const [first, second] = layout({ form: 'bars' }).layers
    expect((second?.x[0] ?? 0) - (first?.x[0] ?? 0)).toBe(columnWidth('bars', 100, 2) + 2)
  })

  it('puts the band first, so lines and dots are drawn over it', () => {
    const layers = layout({ form: 'line', band: { label: 'p95', low: [1, null], high: [9, 9] } }).layers
    expect(layers[0]?.key).toBe(BAND)
    expect(layers[0]?.t).toEqual([0])
  })
})

describe('a series of the period before', () => {
  const before: Series = { ...bad, key: 'before', before: true, values: [6, 6, 6, 6] }

  it('is a line over the stack, at its own height', () => {
    const layers = layout({ series: [ok, before] }).layers
    const last = layers.at(-1)
    expect(last?.key).toBe('before')
    expect(new Set(last?.hi).size).toBe(1)
    expect(last?.hi[0]).toBeGreaterThan(layers[0]?.hi[1] ?? 0)
  })

  it('leaves the width of the bars to the series of now', () => {
    expect(layout({ form: 'bars', series: [ok, before] }).w).toBe(layout({ form: 'bars', series: [ok] }).w)
  })

  it('does not count as a measured zero', () => {
    expect(zeroBuckets([{ ...before, values: [0, 0, 0, 0] }], none, 4)).toEqual([])
  })
})

describe('zeroBuckets', () => {
  it('tells a measured zero from a gap', () => {
    expect(zeroBuckets([ok, bad], none, 4)).toEqual([3])
  })
})
