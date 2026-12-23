import { clamp } from '../../../lib/stats'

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

const KEEP = 96

/** The start: everything in sight and in the middle, never blown up. */
export const fitView = (content: Area, stage: Area): View => {
  const pad = padOf(stage)
  const z = Math.min(
    LARGEST_FIT,
    Math.max(1, stage.width - pad.x * 2) / Math.max(1, content.width),
    Math.max(1, stage.height - pad.y * 2) / Math.max(1, content.height),
  )
  return { x: (stage.width - content.width * z) / 2, y: (stage.height - content.height * z) / 2, z }
}

/** How far a reader may zoom: out to the start or to 40%, in to 250%. */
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
