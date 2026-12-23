import type { Face } from './fold'
import type { GraphEdge } from './graph'
import type { Layout } from './layout'
import { columnWidth, HEAD, LEG, speaker } from './node'
import type { Rect } from './viewport'

export type Spot = Rect & { job: number; box: string }

export type Arrow = 'ArrowUp' | 'ArrowDown' | 'ArrowLeft' | 'ArrowRight'

const arrows: ReadonlySet<string> = new Set(['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'])

export const isArrow = (key: string): key is Arrow => arrows.has(key)

/** Where each job that can be seen stands on the canvas: its row in the node of its matrix, or a whole node when it is alone or stands for a folded matrix. */
export const spotsOf = (faces: readonly Face[], layout: Layout): Spot[] =>
  faces.flatMap((face) => {
    const at = layout.boxes.get(face.id)
    const lead = speaker(face)
    if (!at || !lead) return []
    if (face.rows.length === 0)
      return [{ job: lead.id, box: face.id, x: at.x, y: at.y, width: at.width, height: at.height }]
    const width = columnWidth(face)
    const lines = Math.ceil(face.rows.length / Math.round(at.width / width))
    return face.rows.map((l, i) => ({
      job: l.job.id,
      box: face.id,
      x: at.x + Math.floor(i / lines) * width,
      y: at.y + HEAD + (i % lines) * LEG,
      width,
      height: LEG,
    }))
  })

/** The spot of a job, or one of the matrix that is folded over it. */
export const spotOf = (
  job: number | null,
  faces: readonly Face[],
  spots: readonly Spot[],
): Spot | undefined => {
  const own = spots.find((s) => s.job === job)
  if (own) return own
  const around = faces.find((f) => f.legs.some((l) => l.job.id === job))
  return around && spots.find((s) => s.box === around.id)
}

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
