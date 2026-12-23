import { clamp } from '../../../lib/stats'
import type { Flow } from './layout'

/** Where the picture stands on the stage: its top left corner in stage pixels, and its scale. */
export type View = { x: number; y: number; z: number }

export type Area = { width: number; height: number }

export type Rect = Area & { x: number; y: number }

export type Limits = { least: number; most: number }

export const STEP = 1.25

const padOf = (stage: Area): { x: number; y: number } => ({
  x: Math.min(28, stage.width * 0.04),
  y: Math.min(24, stage.height * 0.05),
})

const LARGEST_FIT = 1.1

const TIGHT = 2 / 3

const CLEAR = 6

const MARGIN = 10

const KEEP = 96

/** Everything in sight and in the middle, never blown up. */
export const fitView = (content: Area, stage: Area): View => {
  const pad = padOf(stage)
  const z = Math.min(
    LARGEST_FIT,
    Math.max(1, stage.width - pad.x * 2) / Math.max(1, content.width),
    Math.max(1, stage.height - pad.y * 2) / Math.max(1, content.height),
  )
  return { x: (stage.width - content.width * z) / 2, y: (stage.height - content.height * z) / 2, z }
}

/** Whether all of a picture is in sight at a scale, if need be with a third of the usual room around it. */
export const isAllSeenAt = (z: number, content: Area, stage: Area): boolean => {
  const pad = padOf(stage)
  return (
    content.width * z + pad.x * TIGHT <= stage.width && content.height * z + pad.y * TIGHT <= stage.height
  )
}

const beginAt = (size: number, room: number, pad: number, from: number): number =>
  size + pad * TIGHT <= room ? (room - size) / 2 : clamp(room / 2 - from, room - pad - size, pad)

const LONG = { x: 'width', y: 'height' } as const

type Axis = keyof typeof LONG

const edgesOf = (v: View, part: Rect, axis: Axis): [from: number, to: number] => [
  v[axis] + part[axis] * v.z,
  v[axis] + (part[axis] + part[LONG[axis]]) * v.z,
]

type Start = { content: Area; stage: Area; first: Rect; names: readonly Rect[] }

const lossOf = (v: View, name: Rect, stage: Area, axis: Axis): number => {
  if (!isSeen(v, name, stage)) return 0
  const [from, to] = edgesOf(v, name, axis)
  const [spare, head] = axis === 'x' ? [MARGIN * v.z, 2] : [0, 1]
  return (from < -spare ? head : 0) + (to > stage[LONG[axis]] + spare ? 1 : 0)
}

const tidied = (v: View, { content, stage, first, names }: Start, axis: Axis): View => {
  const room = stage[LONG[axis]]
  const pad = padOf(stage)[axis]
  const least = room - pad - content[LONG[axis]] * v.z
  const [top, end] = edgesOf(v, first, axis)
  const isHeld = (by: number): boolean =>
    v[axis] + by >= least && v[axis] + by <= pad && top + by >= CLEAR && end + by <= room - CLEAR
  const moves = names.flatMap((n) => {
    if (lossOf(v, n, stage, axis) === 0) return []
    const [from, to] = edgesOf(v, n, axis)
    const ways = [CLEAR - from, -1 - to, room - CLEAR - to, room + 1 - from]
    return ways.filter((by) => Math.abs(by) <= to - from + CLEAR && isHeld(by))
  })
  let best = { view: v, loss: moves.length > 0 ? Infinity : 0 }
  for (const by of [0, ...new Set(moves)].toSorted((a, b) => Math.abs(a) - Math.abs(b))) {
    const view = axis === 'x' ? { x: v.x + by, y: v.y, z: v.z } : { x: v.x, y: v.y + by, z: v.z }
    const loss = names.reduce((sum, n) => sum + lossOf(view, n, stage, axis), 0)
    if (loss < best.loss) best = { view, loss }
  }
  return best.view
}

/** The start: everything in sight, unless that is further out than `least`; then as much as fits at that scale, around one part of the picture, moved a little where that cuts fewer names at the edges. A name that lost its beginning counts for two. */
export const startView = (
  content: Area,
  stage: Area,
  least: number,
  first?: Rect,
  names: readonly Rect[] = [],
): View => {
  const whole = fitView(content, stage)
  if (whole.z >= least || !first) return whole
  const pad = padOf(stage)
  const v = {
    x: beginAt(content.width * least, stage.width, pad.x, (first.x + first.width / 2) * least),
    y: beginAt(content.height * least, stage.height, pad.y, (first.y + first.height / 2) * least),
    z: least,
  }
  const start = { content, stage, first, names }
  return tidied(tidied(v, start, 'x'), start, 'y')
}

const NARROW = 832

/** Which way a run is read in a room: the first that shows all of it at a scale of `least`. A wide room begins with from left to right and keeps to it where no way does; a narrow one prefers from top to bottom in the same way. */
export const flowIn = (room: Area, least: number, sizeOf: (flow: Flow) => Area): Flow => {
  const isWide = room.width >= NARROW
  const ways: Flow[] = isWide ? ['across', 'down'] : ['down', 'narrow', 'across']
  return ways.find((way) => isAllSeenAt(least, sizeOf(way), room)) ?? (isWide ? 'across' : 'narrow')
}

/** How far a reader may zoom: out to everything or to 40%, in to 250%. */
export const limitsOf = (content: Area, stage: Area): Limits => ({
  least: Math.min(0.4, fitView(content, stage).z),
  most: 2.5,
})

/** Scales by a factor and leaves the point under the pointer where it is. */
export const zoomAt = (v: View, at: { x: number; y: number }, factor: number, limits: Limits): View => {
  const z = clamp(v.z * factor, limits.least, limits.most)
  return { x: at.x - ((at.x - v.x) * z) / v.z, y: at.y - ((at.y - v.y) * z) / v.z, z }
}

/** The view a share of the way from one to another. */
export const between = (from: View, to: View, share: number): View => ({
  x: from.x + (to.x - from.x) * share,
  y: from.y + (to.y - from.y) * share,
  z: from.z + (to.z - from.z) * share,
})

/** Moves a view back just enough that part of the picture stays on the stage. */
export const heldView = (v: View, content: Area, stage: Area): View => {
  const w = content.width * v.z
  const h = content.height * v.z
  const keepX = Math.min(KEEP, w, stage.width / 2)
  const keepY = Math.min(KEEP, h, stage.height / 2)
  return {
    x: clamp(v.x, keepX - w, stage.width - keepX),
    y: clamp(v.y, keepY - h, stage.height - keepY),
    z: v.z,
  }
}

const shift = (from: number, size: number, room: number, pad: number): number => {
  if (size + pad * 2 > room) return pad - from
  if (from < pad) return pad - from
  return Math.min(0, room - pad - (from + size))
}

/** The least move that brings a part of the picture fully in sight; the same view when it already is. */
export const revealView = (v: View, part: Rect, stage: Area, pad = 24): View => {
  const dx = shift(v.x + part.x * v.z, part.width * v.z, stage.width, pad)
  const dy = shift(v.y + part.y * v.z, part.height * v.z, stage.height, pad)
  return dx === 0 && dy === 0 ? v : { x: v.x + dx, y: v.y + dy, z: v.z }
}

/** The view in which a part of the picture that moved stands on the stage where it stood. */
export const stayView = (v: View, from: Pick<Rect, 'x' | 'y'>, to: Pick<Rect, 'x' | 'y'>): View => ({
  x: v.x + (from.x - to.x) * v.z,
  y: v.y + (from.y - to.y) * v.z,
  z: v.z,
})

/** The part of the picture nearest to the middle of the stage. */
export const centred = <T extends Rect>(v: View, parts: readonly T[], stage: Area): T | undefined => {
  const x = (stage.width / 2 - v.x) / v.z
  const y = (stage.height / 2 - v.y) / v.z
  const away = (p: Rect): number =>
    Math.hypot(Math.max(p.x - x, 0, x - p.x - p.width), Math.max(p.y - y, 0, y - p.y - p.height))
  return parts.toSorted((a, b) => away(a) - away(b))[0]
}

/** Whether a part of the picture, or a corner of it, is on the stage. */
export const isSeen = (v: View, { x, y, width, height }: Rect, stage: Area): boolean =>
  v.x + x * v.z < stage.width &&
  v.y + y * v.z < stage.height &&
  v.x + (x + width) * v.z > 0 &&
  v.y + (y + height) * v.z > 0

/** How much of a node can still be read at a scale: all of it, not the times of a matrix, or names and strips only. */
export type Detail = 'all' | 'most' | 'names'

export const detailAt = (z: number): Detail => (z >= 0.68 ? 'all' : z >= 0.46 ? 'most' : 'names')

const READABLE = 0.82

const LARGEST_TEXT = 2.2

const NOTCHES = 1.1

/** How much larger than the picture its text is drawn, so that it stays readable far out; it moves in small steps, so a zoom does not write every node again. */
export const textScale = (z: number): number =>
  z >= READABLE
    ? 1
    : Math.min(LARGEST_TEXT, NOTCHES ** Math.round(Math.log(READABLE / z) / Math.log(NOTCHES)))

const FARTHEST = Math.floor(Math.log(LARGEST_TEXT) / Math.log(NOTCHES))

/** The least scale of each size that the text is drawn at, from the largest text to that of the picture itself. */
export const TEXT_SCALES: readonly number[] = Array.from(
  { length: FARTHEST + 1 },
  (_, i) => (READABLE / NOTCHES ** (FARTHEST - i + 0.5)) * 1.001,
)

const DOT_GAP = 24

const CLOSEST = 14

/** The patch of dots to lay under a view, or null while the one that is there still covers it; the dots thin out as the picture gets small. */
export const dotPatch = (
  v: View,
  stage: Area,
  now: Rect,
  gapNow: number,
): { rect: Rect; gap: number } | null => {
  let gap = DOT_GAP
  while (gap * v.z < CLOSEST) gap *= 2
  const left = -v.x / v.z
  const top = -v.y / v.z
  const width = stage.width / v.z
  const height = stage.height / v.z
  const covered =
    gap === gapNow &&
    now.x <= left &&
    now.y <= top &&
    now.x + now.width >= left + width &&
    now.y + now.height >= top + height
  if (covered) return null
  const snap = (n: number): number => Math.floor(n / gap) * gap
  return {
    gap,
    rect: {
      x: snap(left - width),
      y: snap(top - height),
      width: snap(width * 3) + gap,
      height: snap(height * 3) + gap,
    },
  }
}
