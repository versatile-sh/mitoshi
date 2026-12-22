import { clamp } from '../../../lib/stats'

/** Where the picture stands on the stage: its top left corner in stage pixels, and its scale. */
export type View = { x: number; y: number; z: number }

export type Area = { width: number; height: number }

export type Rect = Area & { x: number; y: number }

export type Limits = { least: number; most: number }

export const STEP = 1.25

const PAD = { x: 28, y: 24 }

const LARGEST_FIT = 1.1

const KEEP = 96

/** The start: everything in sight and in the middle, never blown up. */
export const fitView = (content: Area, stage: Area): View => {
  const z = Math.min(
    LARGEST_FIT,
    Math.max(1, stage.width - PAD.x * 2) / Math.max(1, content.width),
    Math.max(1, stage.height - PAD.y * 2) / Math.max(1, content.height),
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
