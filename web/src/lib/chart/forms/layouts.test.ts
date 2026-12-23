import { describe, expect, it } from 'vite-plus/test'
import { cellStep, hottest, labelLeft, namedEdges, peakOf, shade, shadeWithin, strideOf } from './grid'
import { nearest, type PlacedPoint } from './Scatter'
import { squarify } from './squarify'
import { isRest, nameIn, tileAt, tilesOf, TREEMAP_MAX } from './treemapLayout'

const at = (x: number, y: number, r = 5): PlacedPoint => ({
  x,
  y,
  r,
  point: { id: `${x}`, x, y, color: 'red', label: '' },
})

const inSpans = (v: number): number => shadeWithin(v, [10, 60, 300])

const node = (id: string, value: number) => ({ id, label: id, value, color: 'red' })

describe('a heat grid', () => {
  const values = [
    [0, null, 3],
    [9, 1, null],
  ]

  it('finds its peak and where it stands', () => {
    expect(peakOf(values)).toBe(9)
    expect(hottest(values)).toEqual({ row: 1, col: 0 })
    expect(hottest([[null]])).toEqual({ row: 0, col: 0 })
  })

  it('paints nothing for zero and the full hue at the peak', () => {
    expect(shade(0, 9)).toBe(0)
    expect(shade(9, 9)).toBe(1)
    expect(shade(1, 9)).toBeGreaterThan(0.14)
    expect(shade(5, 0)).toBe(0)
  })

  it('gives each span of `bounds` one shade, so that one long wait does not hide the others', () => {
    expect(inSpans(0)).toBe(0)
    expect(inSpans(2)).toBe(inSpans(10))
    expect(inSpans(61)).toBe(inSpans(300))
    expect(inSpans(301)).toBe(1)
    expect(inSpans(90_000)).toBe(1)
    const shades = [10, 60, 300].map(inSpans)
    expect(shades).toEqual(shades.toSorted((a, b) => a - b))
  })

  it('names every column that fits and keeps one step when they do not', () => {
    expect(strideOf(['00:00'], 60)).toBe(1)
    expect(strideOf(['00:00'], 15)).toBe(3)
  })

  it('names the edges of a row of spans at one step, and always the open end', () => {
    const edges = ['0', '2m', '4m', '6m', '8m', '10m', '12m', '14m']
    expect(namedEdges(edges, 60, false)).toEqual([0, 1, 2, 3, 4, 5, 6, 7])
    expect(namedEdges(edges, 13, false)).toEqual([0, 3, 6])
    expect(namedEdges([...edges.slice(0, 7), 'more'], 13, true)).toEqual([0, 3, 7])
    expect(namedEdges([], 13, false)).toEqual([])
  })

  it('centres a name under its cell, or starts it at the edge of the cell where it is too long', () => {
    const width = 5 * 6.6
    expect(labelLeft(1, '00:00', 60, 600)).toBeCloseTo(90 - width / 2)
    expect(labelLeft(4, '04:00', 12, 288)).toBe(48)
    expect(labelLeft(0, '00:00', 12, 288)).toBe(0)
    expect(labelLeft(23, '23:00', 12, 288)).toBeCloseTo(288 - width)
  })

  it('walks with the arrows and stops at its edges', () => {
    expect(cellStep('ArrowDown', { row: 0, col: 1 }, 2, 3)).toEqual({ row: 1, col: 1 })
    expect(cellStep('ArrowDown', { row: 1, col: 1 }, 2, 3)).toEqual({ row: 1, col: 1 })
    expect(cellStep('End', { row: 0, col: 0 }, 2, 3)).toEqual({ row: 0, col: 2 })
    expect(cellStep('a', { row: 0, col: 0 }, 2, 3)).toBeNull()
  })
})

describe('nearest', () => {
  it('takes the closest point within reach of a finger', () => {
    expect(nearest([at(10, 10), at(30, 10)], 24, 10)).toBe(1)
  })

  it('takes none when every point is far', () => {
    expect(nearest([at(10, 10)], 80, 80)).toBe(-1)
  })
})

describe('squarify', () => {
  const into = { x: 0, y: 0, w: 200, h: 100 }

  it('gives every value its share of the area', () => {
    const boxes = squarify([50, 30, 20], into)
    expect(boxes.map((b) => Math.round((b.w * b.h) / 200))).toEqual([50, 30, 20])
  })

  it('keeps every box inside', () => {
    for (const b of squarify([9, 7, 5, 3, 2, 1, 1, 1], into)) {
      expect(b.x + b.w).toBeLessThanOrEqual(200.001)
      expect(b.y + b.h).toBeLessThanOrEqual(100.001)
    }
  })

  it('answers empty boxes for nothing', () => {
    expect(squarify([], into)).toEqual([])
    expect(squarify([1], { ...into, w: 0 })).toEqual([{ x: 0, y: 0, w: 0, h: 0 }])
  })
})

describe('tilesOf', () => {
  it('drops what has no size and sorts the rest', () => {
    const tiles = tilesOf([node('a', 1), node('b', 5), node('c', 0), node('d', Number.NaN)], 300, 200)
    expect(tiles.map((t) => t.id)).toEqual(['b', 'a'])
  })

  it('names a group and puts its parts inside it', () => {
    const tiles = tilesOf([{ ...node('g', 10), children: [node('x', 6), node('y', 4)] }], 300, 200)
    expect(tiles.map((t) => [t.id, t.group, t.within])).toEqual([
      ['g', true, undefined],
      ['x', false, 'g'],
      ['y', false, 'g'],
    ])
    expect(tiles[tileAt(tiles, 5, 60)]?.id).toBe('x')
    expect(tiles[tileAt(tiles, 5, 5)]?.id).toBe('g')
    expect(tileAt(tiles, 400, 5)).toBe(-1)
  })

  it('folds a long tail into one box that says how many it holds', () => {
    const many = Array.from({ length: 5000 }, (_, i) => node(`n${i}`, i + 1))
    const tiles = tilesOf(many, 800, 400)
    const rest = tiles.find((t) => isRest(t.id))
    expect(tiles).toHaveLength(TREEMAP_MAX)
    expect(rest?.label).toBe(`${5000 - TREEMAP_MAX + 1} more`)
  })
})

describe('nameIn', () => {
  it('writes the whole name, then the part that tells it apart, and cuts that one last', () => {
    const tile = { label: 'orders-api · nightly', short: 'nightly' }
    expect(nameIn(tile, 500, 'x')).toBe('orders-api · nightly')
    expect(nameIn(tile, 60, 'x')).toBe('nightly')
    expect(nameIn(tile, 40, 'x')).toMatch(/^nig.*…$/)
    expect(nameIn({ label: 'orders-api' }, 40, 'x')).toMatch(/^ord.*…$/)
  })
})
