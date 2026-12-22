import type { Plot } from '../chartKit'

export type NamedPoint = { id: string; name: string; x: number; y: number; r: number }

export type PointName = { id: string; name: string; x: number; y: number; w: number }

/** The most names drawn beside the points of one scatter. */
export const NAMES_MAX = 24

const TALL = 12
const GAP = 4

type Box = { x0: number; x1: number; y0: number; y1: number }

const boxOf = (n: PointName): Box => ({ x0: n.x, x1: n.x + n.w, y0: n.y - TALL / 2, y1: n.y + TALL / 2 })

const meets = (a: Box, b: Box): boolean =>
  a.x0 < b.x1 + GAP && b.x0 < a.x1 + GAP && a.y0 < b.y1 && b.y0 < a.y1

const covers = (p: NamedPoint, b: Box): boolean => {
  const dx = Math.max(b.x0 - p.x, 0, p.x - b.x1)
  const dy = Math.max(b.y0 - p.y, 0, p.y - b.y1)
  return Math.hypot(dx, dy) < p.r
}

/** Where the name of a point can stand: beside it, under it or over it, never on another point, another name or outside the plot. The points at the top right are named first and one with no free place keeps its tooltip. */
export const pointNames = (
  points: readonly NamedPoint[],
  plot: Plot,
  width: (name: string) => number,
): PointName[] => {
  const out: PointName[] = []
  const first = points.toSorted((a, b) => b.x - b.y - (a.x - a.y))
  for (const p of first) {
    if (out.length === NAMES_MAX) break
    const w = width(p.name)
    const beside = p.r + GAP
    const under = p.r + GAP + TALL / 2
    const near = p.r * 0.7 + GAP
    const at = [
      { x: p.x + beside, y: p.y },
      { x: p.x - beside - w, y: p.y },
      { x: p.x - w / 2, y: p.y + under },
      { x: p.x - w / 2, y: p.y - under },
      { x: p.x + near, y: p.y - near - TALL / 2 },
      { x: p.x - near - w, y: p.y - near - TALL / 2 },
      { x: p.x + near, y: p.y + near + TALL / 2 },
      { x: p.x - near - w, y: p.y + near + TALL / 2 },
    ]
      .map(({ x, y }): PointName => ({ id: p.id, name: p.name, w, x, y }))
      .find((n) => {
        const box = boxOf(n)
        return (
          box.x0 >= 0 &&
          box.x1 <= plot.w &&
          box.y0 >= 0 &&
          box.y1 <= plot.h &&
          !points.some((o) => o !== p && covers(o, box)) &&
          !out.some((o) => meets(boxOf(o), box))
        )
      })
    if (at) out.push(at)
  }
  return out
}
