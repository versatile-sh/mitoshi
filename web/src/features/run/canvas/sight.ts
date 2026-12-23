import { tickLabel } from '../../../lib/chart/tickLabel'
import { clamp } from '../../../lib/stats'
import { TICK_STEPS } from '../chart'
import type { Spot } from './gestures'

/** How far in a timeline is: `zoom` counts for the time and the rows alike, 1 at the start; `squeeze` makes the rows alone lower, 1 at the start. */
export type Zoom = { zoom: number; squeeze: number }

/** What of a timeline is in sight: how far in it is; the second at the left edge; the pixels of its rows above the upper edge. */
export type Sight = Zoom & { from: number; top: number }

/** What there is to see and the room for it: seconds on a width, plain rows of `row` pixels at the start on a height. `first` is the `top` where a scroll begins: 0 in a panel, less on a page that has more above the rows. */
export type Reach = {
  span: number
  width: number
  rows: number
  row: number
  height: number
  first: number
}

/** A point of the picture: a second, and how many plain rows lie above it. */
export type Point = { at: number; row: number }

/** A stretch of time in seconds. */
export type Stretch = { from: number; to: number }

const STEP = 1.6

const SIDE = 8

const CLOSEST = 96

const FARTHEST = 0.25

const LOWEST_ROW = 3

const TALLEST_ROW = 72

const TICK_ROOM = 72

const LETTER = 6.6

const BESIDE = 6

const wholePx = ({ span, width }: Reach): number => Math.max(1, width - SIDE * 2) / Math.max(1, span)

/** The pixels of one second: at the start the whole run takes the width, further in it grows and further out it gets narrower. */
export const pxOf = ({ zoom }: Zoom, reach: Reach): number => {
  const whole = wholePx(reach)
  return clamp(whole * zoom, whole * FARTHEST, Math.max(whole, CLOSEST))
}

/** The height of a plain row: it grows and shrinks with the time, until it has room for the names of the steps. */
export const rowPxOf = ({ zoom, squeeze }: Zoom, { row }: Reach): number =>
  clamp(row * zoom * squeeze, Math.min(row, LOWEST_ROW), Math.max(row, TALLEST_ROW))

/** The height that shows rows once what is above them is scrolled away. */
export const viewOf = ({ height, first }: Reach): number => height - first

const allRows = ({ row, rows, height }: Reach): number =>
  Math.min(1, Math.max(LOWEST_ROW, height / Math.max(1, rows)) / row)

/** The least and the most a zoom can be: out to a quarter, or as far as every row needs to be on the screen, and in to single seconds. */
export const limitsOf = (reach: Reach, squeeze = 1): { least: number; most: number } => ({
  least: Math.min(FARTHEST, allRows(reach) / squeeze),
  most: Math.max(1, TALLEST_ROW / (reach.row * squeeze), CLOSEST / wholePx(reach)),
})

/** Keeps a sight inside the limits of its zoom and inside the run, which stands at the left and at the top where it is smaller than the panel. */
export const heldSight = (s: Sight, reach: Reach): Sight => {
  const squeeze = clamp(s.squeeze, allRows(reach), 1)
  const { least, most } = limitsOf(reach, squeeze)
  const held: Zoom = { zoom: clamp(s.zoom, least, most), squeeze }
  const px = pxOf(held, reach)
  const first = -SIDE / px
  const last = reach.span + (SIDE - reach.width) / px
  const below = reach.rows * rowPxOf(held, reach) - viewOf(reach)
  return {
    ...held,
    from: last - first < 1e-6 ? first : clamp(s.from, first, last),
    top: clamp(s.top, reach.first, Math.max(reach.first, below)),
  }
}

/** The start: the whole time on the width, and rows that say all they have to say. */
export const startSight = (reach: Reach): Sight =>
  heldSight({ zoom: 1, squeeze: 1, from: 0, top: reach.first }, reach)

/** Everything on one screen: the whole time on the width and every row, as far as the rows can still be told apart. */
export const fitSight = (reach: Reach): Sight =>
  heldSight({ zoom: 1, squeeze: 0, from: 0, top: reach.first }, reach)

/** The point of the picture at a spot of the panel. */
export const pointAt = (s: Sight, spot: Spot, reach: Reach): Point => ({
  at: s.from + spot.x / pxOf(s, reach),
  row: (s.top + spot.y) / rowPxOf(s, reach),
})

/** Where on the panel a point of the picture is. */
export const spotOf = (s: Sight, point: Point, reach: Reach): Spot => ({
  x: (point.at - s.from) * pxOf(s, reach),
  y: point.row * rowPxOf(s, reach) - s.top,
})

/** The sight at a zoom that has one point of the picture at one spot of the panel, in time and in the rows, as far as the run goes. */
export const sightAt = (point: Point, spot: Spot, { zoom, squeeze }: Zoom, reach: Reach): Sight => {
  const { least, most } = limitsOf(reach, squeeze)
  const next: Zoom = { zoom: clamp(zoom, least, most), squeeze }
  return heldSight(
    {
      ...next,
      from: point.at - spot.x / pxOf(next, reach),
      top: point.row * rowPxOf(next, reach) - spot.y,
    },
    reach,
  )
}

/** The zoom one press further in or out, which always stops at the start on its way. */
export const nextZoom = (zoom: number, direction: 1 | -1): number => {
  const now = Math.abs(zoom - 1) < 0.005 ? 1 : zoom
  const next = direction > 0 ? now * STEP : now / STEP
  return (now - 1) * (next - 1) < 0 ? 1 : next
}

/** Moves the picture by so many pixels, to the right and down when positive. */
export const slideSight = (s: Sight, dx: number, dy: number, reach: Reach): Sight =>
  heldSight({ ...s, from: s.from - dx / pxOf(s, reach), top: s.top - dy }, reach)

/** The same sight when a stretch of time is in it, else the one that starts a little before that stretch. */
export const sightOf = (s: Sight, { from, to }: Stretch, reach: Reach): Sight => {
  const px = pxOf(s, reach)
  const left = (from - s.from) * px
  const right = (to - s.from) * px
  const least = Math.min(40, right - left)
  const shown = Math.min(right, reach.width) - Math.max(left, 0)
  return shown >= least ? s : heldSight({ ...s, from: from - (reach.width * 0.15) / px }, reach)
}

/** The least move that brings a row fully in sight, from its upper to its lower edge in plain rows; the same sight when it is. */
export const sightOfRow = (s: Sight, upper: number, lower: number, reach: Reach): Sight => {
  const row = rowPxOf(s, reach)
  const over = s.top - upper * row
  const under = lower * row - (s.top + viewOf(reach))
  if (over <= 0 && under <= 0) return s
  return heldSight({ ...s, top: over > 0 ? s.top - over : s.top + Math.min(under, -over) }, reach)
}

/** The point the zoom tools leave in place: the middle of the picked job as far as it is in sight, else the step in the middle of all that start in sight. */
export const pivotOf = (
  seen: Stretch & { top: number; bottom: number },
  picked: (Stretch & { row: number }) | null,
  starts: readonly Point[],
): Point => {
  const inRows = (row: number): boolean => row >= seen.top && row <= seen.bottom
  if (picked && inRows(picked.row) && picked.from < seen.to && picked.to > seen.from)
    return { at: (Math.max(picked.from, seen.from) + Math.min(picked.to, seen.to)) / 2, row: picked.row }
  const near = starts
    .filter((p) => p.at >= seen.from && p.at <= seen.to && inRows(p.row))
    .toSorted((a, b) => a.at - b.at)
  return (
    near[Math.floor(near.length / 2)] ?? {
      at: (seen.from + seen.to) / 2,
      row: (seen.top + seen.bottom) / 2,
    }
  )
}

/** How much a row says at its height: all it has; one smaller line without its notes; its name; or only a mark for its state. */
export type Words = 'all' | 'line' | 'name' | 'mark'

/** What a row of a height has room to say; on a phone its name stands above its bars, so that it takes a higher row to say as much. */
export const wordsAt = (height: number, stacked: boolean): Words => {
  const px = Math.round(height)
  if (stacked) return px >= 40 ? 'all' : px >= 22 ? 'line' : px >= 16 ? 'name' : 'mark'
  return px >= 30 ? 'all' : px >= 16 ? 'line' : px >= 10 ? 'name' : 'mark'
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

/** The name of a moment on the axis: where it is written, and whether it begins or ends there. */
export type TickName = { text: string; x: number; anchor: 'start' | 'end' }

/** The names of the moments: each right of its line, or left of it where the run ends too soon for that. A name that would lie on the one before is left out. */
export const namesOfTicks = (
  ticks: readonly number[],
  at: (second: number) => number,
  end: number,
): TickName[] => {
  const names: TickName[] = []
  let taken = -Infinity
  for (const tick of ticks) {
    const text = tickLabel(tick)
    const x = at(tick)
    const width = BESIDE + text.length * LETTER
    if (tick === 0 || x + width <= end) names.push({ text, x: x + BESIDE, anchor: 'start' })
    else if (x - width >= taken + BESIDE) names.push({ text, x: x - BESIDE, anchor: 'end' })
    taken = x + width
  }
  return names
}
