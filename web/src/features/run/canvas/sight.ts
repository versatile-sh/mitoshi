import { clamp } from '../../../lib/stats'
import { TICK_STEPS } from '../chart'

/** What of a time axis is in sight: the second at its left edge, and how many pixels one second takes. */
export type Sight = { from: number; px: number }

/** The axis a sight moves on: how many seconds it has, and how many pixels there are to show them. */
export type Reach = { span: number; width: number }

export const TIME_STEP = 1.6

const SIDE = 8

const CLOSEST = 96

const TICK_ROOM = 72

const pxLimits = ({ span, width }: Reach): { least: number; most: number } => {
  const least = Math.max(1, width - SIDE * 2) / Math.max(1, span)
  return { least, most: Math.max(CLOSEST, least) }
}

/** The start: the whole run between two thin margins. */
export const fitSight = (reach: Reach): Sight => {
  const { least } = pxLimits(reach)
  return { from: -SIDE / least, px: least }
}

/** Keeps a sight inside the run, so that no empty time comes into view. */
export const heldSight = (s: Sight, reach: Reach): Sight => {
  const { least, most } = pxLimits(reach)
  const px = clamp(s.px, least, most)
  const first = -SIDE / px
  const last = reach.span + SIDE / px - reach.width / px
  return { from: last <= first ? first : clamp(s.from, first, last), px }
}

/** Scales the time by a factor and leaves the moment under the pointer where it is; from the whole run down to single seconds. */
export const zoomSight = (s: Sight, x: number, factor: number, reach: Reach): Sight => {
  const { least, most } = pxLimits(reach)
  const px = clamp(s.px * factor, least, most)
  return heldSight({ from: s.from + x / s.px - x / px, px }, reach)
}

/** Moves the time by so many pixels, to the right when positive. */
export const slideSight = (s: Sight, dx: number, reach: Reach): Sight =>
  heldSight({ from: s.from - dx / s.px, px: s.px }, reach)

/** The same sight when a stretch of time is in it, else the one that starts a little before that stretch. */
export const sightOf = (s: Sight, from: number, to: number, reach: Reach): Sight => {
  const left = (from - s.from) * s.px
  const right = (to - s.from) * s.px
  const least = Math.min(40, right - left)
  const shown = Math.min(right, reach.width) - Math.max(left, 0)
  return shown >= least ? s : heldSight({ from: from - (reach.width * 0.15) / s.px, px: s.px }, reach)
}

/** How far in a sight is, 1 when the whole run is shown. */
export const zoomOfSight = (s: Sight, reach: Reach): number => s.px / pxLimits(reach).least

/** A stretch of time in seconds. */
export type Stretch = { from: number; to: number }

/** The moment the zoom tools leave in place: the middle of the picked job as far as it is in sight, else where half of the steps in sight have started. */
export const pivotOf = (seen: Stretch, picked: Stretch | null, starts: readonly number[]): number => {
  if (picked && picked.from < seen.to && picked.to > seen.from)
    return (Math.max(picked.from, seen.from) + Math.min(picked.to, seen.to)) / 2
  const near = starts.filter((s) => s >= seen.from && s <= seen.to).toSorted((a, b) => a - b)
  return near[Math.floor(near.length / 2)] ?? (seen.from + seen.to) / 2
}

const stepAt = (px: number): number => {
  const step = TICK_STEPS.find((t) => t * px >= TICK_ROOM)
  if (step !== undefined) return step
  let far = TICK_STEPS.at(-1) ?? 1
  while (far * px < TICK_ROOM) far *= 2
  return far
}

/** The round moments to write on the axis between two seconds, as many as have room for their name. */
export const ticksIn = (from: number, to: number, px: number): number[] => {
  const step = stepAt(px)
  const first = Math.ceil(Math.max(0, from) / step)
  const last = Math.floor(to / step)
  return Array.from({ length: Math.max(0, last - first + 1) }, (_, i) => (first + i) * step)
}
