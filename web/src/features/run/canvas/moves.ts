import type { GraphEdge } from './graph'
import type { Layout } from './layout'
import { HEAD, LEG, legColumns, NODE_WIDTH } from './node'
import type { Box } from './plan'
import type { Rect } from './viewport'

export type Spot = Rect & { job: number; box: string }

export type Arrow = 'ArrowUp' | 'ArrowDown' | 'ArrowLeft' | 'ArrowRight'

const arrows: ReadonlySet<string> = new Set(['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'])

export const isArrow = (key: string): key is Arrow => arrows.has(key)

/** Where each job stands on the canvas: a node of its own, or its row in the node of its matrix. */
export const spotsOf = (boxes: readonly Box[], layout: Layout): Spot[] =>
  boxes.flatMap((box) => {
    const at = layout.boxes.get(box.id)
    if (!at) return []
    if (box.legs.length === 1)
      return box.legs.map((l) => ({
        job: l.job.id,
        box: box.id,
        x: at.x,
        y: at.y,
        width: at.width,
        height: at.height,
      }))
    const rows = Math.ceil(box.legs.length / legColumns(box.legs.length))
    return box.legs.map((l, i) => ({
      job: l.job.id,
      box: box.id,
      x: at.x + Math.floor(i / rows) * NODE_WIDTH,
      y: at.y + HEAD + (i % rows) * LEG,
      width: NODE_WIDTH,
      height: LEG,
    }))
  })

const middle = (s: Spot): number => s.y + s.height / 2

const nearest = (from: Spot, among: readonly Spot[]): Spot | undefined =>
  among.toSorted(
    (a, b) =>
      Math.abs(middle(a) - middle(from)) - Math.abs(middle(b) - middle(from)) ||
      Math.abs(a.x - from.x) - Math.abs(b.x - from.x),
  )[0]

const aside = (from: Spot, spots: readonly Spot[], links: readonly GraphEdge[], right: boolean): Spot[] => {
  const further = spots.filter((s) => (right ? s.x > from.x : s.x < from.x))
  const own = further.filter((s) => s.box === from.box)
  if (own.length > 0) return own
  const tied = new Set(
    links.flatMap((l) => (right ? (l.from === from.box ? [l.to] : []) : l.to === from.box ? [l.from] : [])),
  )
  const linked = further.filter((s) => tied.has(s.box))
  if (linked.length > 0) return linked
  const next = Math.min(...further.map((s) => Math.abs(s.x - from.x)))
  return further.filter((s) => Math.abs(s.x - from.x) === next)
}

/** The job an arrow leads to: left and right follow the links, up and down the column; the same job at an edge. */
export const jobTowards = (
  job: number,
  key: Arrow,
  spots: readonly Spot[],
  links: readonly GraphEdge[],
): number => {
  const from = spots.find((s) => s.job === job)
  if (!from) return spots[0]?.job ?? job
  if (key === 'ArrowLeft' || key === 'ArrowRight')
    return nearest(from, aside(from, spots, links, key === 'ArrowRight'))?.job ?? job
  const down = key === 'ArrowDown'
  const column = spots.filter(
    (s) => s.x < from.x + from.width && s.x + s.width > from.x && (down ? s.y > from.y : s.y < from.y),
  )
  return nearest(from, column)?.job ?? job
}
