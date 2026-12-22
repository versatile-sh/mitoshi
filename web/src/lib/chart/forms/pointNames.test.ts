import { describe, expect, it } from 'vite-plus/test'
import { NAMES_MAX, pointNames, type NamedPoint, type PointName } from './pointNames'

const plot = { w: 300, h: 120 }
const width = (name: string): number => name.length * 6

const point = (id: string, x: number, y: number, r = 6): NamedPoint => ({ id, name: id, x, y, r })

const names = (points: NamedPoint[], size = plot): PointName[] => pointNames(points, size, width)

const overlap = (a: PointName, b: PointName): boolean =>
  a.x < b.x + b.w && b.x < a.x + a.w && Math.abs(a.y - b.y) < 12

const touches = (n: PointName, p: NamedPoint): boolean => {
  const dx = Math.max(n.x - p.x, 0, p.x - (n.x + n.w))
  const dy = Math.max(n.y - 6 - p.y, 0, p.y - (n.y + 6))
  return Math.hypot(dx, dy) < p.r
}

describe('pointNames', () => {
  it('writes a name to the right of its point, or to the left at the edge', () => {
    const [far, near] = names([point('near', 20, 60), point('far', 290, 60)])
    expect(near).toMatchObject({ id: 'near', x: 30, y: 60 })
    expect(far?.id).toBe('far')
    expect((far?.x ?? 0) + (far?.w ?? 0)).toBeLessThan(290)
  })

  it('never lays a name on another point, another name or outside the plot', () => {
    const points = Array.from({ length: 14 }, (_, i) => point(`service-${i}`, 20 + (i % 5) * 60, 15 + i * 7))
    const placed = names(points)
    expect(placed.length).toBeGreaterThan(3)
    for (const a of placed) {
      expect(a.x).toBeGreaterThanOrEqual(0)
      expect(a.x + a.w).toBeLessThanOrEqual(plot.w)
      expect(points.filter((p) => p.id !== a.id && touches(a, p))).toEqual([])
      expect(placed.filter((b) => b.id !== a.id && overlap(a, b))).toEqual([])
    }
  })

  it('leaves a gap between two names on one line', () => {
    const [right, left] = names([point('left-one', 127, 60), point('right-one', 250, 60)])
    expect(right).toMatchObject({ id: 'right-one', x: 186, y: 60 })
    expect(left).toMatchObject({ id: 'left-one', x: 69, y: 60 })
  })

  it('leaves a point without a name when there is no room for one', () => {
    expect(names([point('a-very-long-name-of-a-repository', 40, 10)], { w: 80, h: 20 })).toEqual([])
  })

  it('names the points at the top right first and stops at its limit', () => {
    const points = Array.from({ length: 200 }, (_, i) =>
      point(`p${i}`, (i % 20) * 90, Math.floor(i / 20) * 38 + 8),
    )
    const placed = names(points, { w: 1900, h: 400 })
    expect(placed).toHaveLength(NAMES_MAX)
    expect(placed[0]?.id).toBe('p19')
  })
})
