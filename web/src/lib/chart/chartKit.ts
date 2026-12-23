import { usd } from '../format'
import { getPrefs, localeOf } from '../prefs'
import { tickLabel } from './tickLabel'

export const MINUTE = 60_000
export const HOUR = 3_600_000
export const DAY = 86_400_000

export type AxisKind = 'seconds' | 'percent' | 'usd' | 'count'

export type Scale = { top: number; ticks: number[] }

export const PAD_X = 8
export const PAD_TOP = 10
export const PAD_BOTTOM = 8
export const BAR_MAX = 24
export const BAR_MIN = 3
export const BAR_GAP = 2
export const MAX_BUCKETS = 48
export const SPARSE_POINTS = 16
export const FEW_RUNS = 20

const SECOND_STEPS = [
  1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14_400, 28_800, 43_200, 86_400, 172_800,
  432_000, 864_000, 1_728_000,
]

const PERCENT_STEPS = [1, 2, 5, 10, 20, 25, 50]

const decades = (min: number): number[] => {
  const out: number[] = []
  for (let e = -2; e <= 9; e++) for (const m of [1, 2, 5]) out.push(Number((m * 10 ** e).toFixed(2)))
  return out.filter((s) => s >= min)
}

const stepsOf = (kind: AxisKind): number[] =>
  kind === 'seconds'
    ? SECOND_STEPS
    : kind === 'percent'
      ? PERCENT_STEPS
      : kind === 'usd'
        ? decades(0.01)
        : decades(1)

const intervals = (max: number, step: number): number => Math.ceil(max / step - 1e-9)

/** Gridline values from zero up to a rounded top: two to four intervals, so three to five labelled lines. */
export const niceScale = (peak: number, kind: AxisKind, floor = 0): Scale => {
  const steps = stepsOf(kind)
  const max = Math.max(Number.isFinite(peak) ? peak : 0, floor, steps[0] ?? 1)
  const step = steps.find((s) => intervals(max, s) <= 4) ?? steps[steps.length - 1] ?? 1
  const n = Math.max(2, intervals(max, step))
  const raw = Array.from({ length: n + 1 }, (_, i) => Number((i * step).toFixed(6)))
  const ticks = kind === 'percent' ? raw.filter((t) => t <= 100) : raw
  return { top: ticks[ticks.length - 1] ?? step, ticks }
}

const LONG_COUNT = 10_000

const SHORT = { notation: 'compact', maximumFractionDigits: 1 } as const

/** A gridline value as its axis writes it, `step` apart from the next one; a count from ten thousand up is short (12.5K), so the labels keep their gutter. */
export const axisLabel = (kind: AxisKind, v: number, step = 0): string => {
  if (kind === 'seconds') return v === 0 ? '0' : tickLabel(Math.round(v), step)
  if (kind === 'percent') return `${v}%`
  if (kind === 'usd') return v === 0 ? '$0' : usd(v)
  return v.toLocaleString(localeOf(getPrefs()), v < LONG_COUNT ? {} : SHORT)
}

const BUCKET_STEPS = [
  MINUTE,
  2 * MINUTE,
  5 * MINUTE,
  10 * MINUTE,
  15 * MINUTE,
  30 * MINUTE,
  HOUR,
  3 * HOUR,
  6 * HOUR,
  12 * HOUR,
  DAY,
  2 * DAY,
  7 * DAY,
]

/** The smallest round bucket width that keeps a span at no more than `MAX_BUCKETS` buckets. */
export const bucketSize = (spanMs: number): number =>
  BUCKET_STEPS.find((s) => spanMs / s <= MAX_BUCKETS) ?? 7 * DAY

const zoneOption = (zone: string): string | undefined => (zone === 'local' ? undefined : zone)

const formatters = new Map<string, Intl.DateTimeFormat>()

type Written = 'day' | 'clock' | 'full' | 'parts'

const WRITTEN: Record<Written, { language: string; options: Intl.DateTimeFormatOptions }> = {
  day: { language: 'en-US', options: { month: 'short', day: 'numeric' } },
  clock: { language: 'en-GB', options: { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } },
  full: {
    language: 'en-US',
    options: { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' },
  },
  parts: {
    language: 'en-US',
    options: {
      hourCycle: 'h23',
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      hour: 'numeric',
      minute: 'numeric',
      second: 'numeric',
    },
  },
}

const formatter = (kind: Written, zone: string): Intl.DateTimeFormat => {
  const key = `${kind}|${zone}`
  const hit = formatters.get(key)
  if (hit) return hit
  const timeZone = zoneOption(zone)
  const { language, options } = WRITTEN[kind]
  const made = new Intl.DateTimeFormat(language, timeZone ? { ...options, timeZone } : options)
  formatters.set(key, made)
  return made
}

export const zoneOffset = (ms: number, zone: string): number => {
  if (zone === 'local') return -new Date(ms).getTimezoneOffset() * MINUTE
  const parts = new Map(
    formatter('parts', zone)
      .formatToParts(new Date(ms))
      .map((p) => [p.type, Number(p.value)]),
  )
  const asUtc = Date.UTC(
    parts.get('year') ?? 1970,
    (parts.get('month') ?? 1) - 1,
    parts.get('day') ?? 1,
    parts.get('hour') ?? 0,
    parts.get('minute') ?? 0,
    parts.get('second') ?? 0,
  )
  return asUtc - Math.floor(ms / 1000) * 1000
}

/** The instant at which a clock in `zone` shows what `wall` shows in UTC. */
export const instantAt = (wall: number, zone: string): number =>
  wall - zoneOffset(wall - zoneOffset(wall, zone), zone)

/** The start of the bucket of `size` ms that holds `ms`, on the wall clock of `zone`. */
export const floorTo = (ms: number, size: number, zone: string): number => {
  const off = zoneOffset(ms, zone)
  return Math.floor((ms + off) / size) * size - off
}

/** Whether an instant starts a day on the wall clock of `zone`. */
export const isMidnight = (ms: number, zone: string): boolean => (ms + zoneOffset(ms, zone)) % DAY === 0

export type Axis = { from: number; to: number }

export type TimeTick = { t: number; label: string; major: boolean }

const TICK_STEPS = [
  MINUTE,
  2 * MINUTE,
  5 * MINUTE,
  10 * MINUTE,
  15 * MINUTE,
  30 * MINUTE,
  HOUR,
  2 * HOUR,
  3 * HOUR,
  6 * HOUR,
  12 * HOUR,
  DAY,
  2 * DAY,
  7 * DAY,
  14 * DAY,
]

export const CHAR_PX = 6.6
export const TICK_GAP = 14

export const dayLabel = (ms: number, zone: string): string => formatter('day', zone).format(ms)

export const clockLabel = (ms: number, zone: string): string => formatter('clock', zone).format(ms)

const LATEST = 8.64e15

/** Whether a number is a time a date can hold. */
export const isInstant = (ms: number): boolean => Math.abs(ms) <= LATEST

export const momentLabel = (ms: number, zone: string): string => formatter('full', zone).format(ms)

/** The day most of the 24 hours from `start` lie in, so that a day cut in another zone keeps its own name. */
const dayFrom = (start: number, zone: string): string => dayLabel(start + DAY / 2, zone)

/** The title of a bucket in a tooltip: a day or the first and the last of several, otherwise the day and the clock span. */
export const bucketTitle = (start: number, end: number, size: number, zone: string): string => {
  if (size >= 2 * DAY) return `${dayFrom(start, zone)} to ${dayFrom(end - DAY, zone)}`
  return size >= DAY ? dayFrom(start, zone) : `${momentLabel(start, zone)} to ${clockLabel(end, zone)}`
}

const boundaries = (from: number, to: number, unit: number, zone: string): number[] => {
  const out: number[] = []
  let t = floorTo(from, unit, zone)
  if (t < from) t = floorTo(t + unit * 1.5, unit, zone)
  for (let guard = 0; t <= to && guard < 2000; guard++) {
    out.push(t)
    t = floorTo(t + unit * 1.5, unit, zone)
  }
  return out
}

/** Round ticks over [from, to] spaced at least a label wide apart for a plot `widthPx` wide, with day starts marked. */
export const timeTicks = (
  from: number,
  to: number,
  widthPx: number,
  zone: string,
  labelChars = 6,
): TimeTick[] => {
  const span = to - from
  if (span <= 0 || widthPx <= 0) return []
  const need = labelChars * CHAR_PX + TICK_GAP * 2
  const step =
    TICK_STEPS.find((s) => (s / span) * widthPx >= need) ?? TICK_STEPS[TICK_STEPS.length - 1] ?? DAY
  const unit = Math.min(step, DAY)
  const stride = Math.max(1, Math.round(step / unit))
  return boundaries(from, to, unit, zone)
    .filter((_, i) => i % stride === 0)
    .map((t) => {
      const day = step >= DAY || isMidnight(t, zone)
      return { t, major: day, label: day ? dayLabel(t, zone) : clockLabel(t, zone) }
    })
}

/** A tick in the middle of each slot of a day or more, named by its first day. Without room for all of them some are left out evenly, never the newest. */
export const slotTicks = ({ from, to }: Axis, size: number, widthPx: number, zone: string): TimeTick[] => {
  const count = Math.round((to - from) / size)
  if (count <= 0 || widthPx <= 0) return []
  const stride = Math.max(1, Math.ceil(((6 * CHAR_PX + TICK_GAP) * count) / widthPx))
  return Array.from({ length: count }, (_, i) => from + i * size)
    .filter((_, i) => (count - 1 - i) % stride === 0)
    .map((start) => ({ t: start + size / 2, label: dayFrom(start, zone), major: true }))
}

export type Placed = { t: number; x: number; left: number; label: string; major: boolean }

/** Pixel positions for ticks: labels are clamped inside the plot and any label that would touch the previous one is dropped. */
export const placeTicks = (ticks: TimeTick[], xOf: (t: number) => number, widthPx: number): Placed[] => {
  const placed: Placed[] = []
  let edge = -Infinity
  for (const tick of ticks) {
    const w = tick.label.length * CHAR_PX
    const x = xOf(tick.t)
    const left = Math.min(Math.max(0, x - w / 2), Math.max(0, widthPx - w))
    if (left < edge + TICK_GAP) continue
    placed.push({ t: tick.t, x, left, label: tick.label, major: tick.major })
    edge = left + w
  }
  return placed
}

export type Plot = { w: number; h: number }

export const innerWidth = (p: Plot): number => Math.max(1, p.w - PAD_X * 2)

export const innerHeight = (p: Plot): number => Math.max(1, p.h - PAD_TOP - PAD_BOTTOM)

export const xScale =
  (axis: Axis, p: Plot) =>
  (t: number): number =>
    PAD_X + ((t - axis.from) / Math.max(1, axis.to - axis.from)) * innerWidth(p)

export const yScale =
  (top: number, p: Plot) =>
  (v: number): number =>
    PAD_TOP + (1 - Math.min(Math.max(v, 0), top) / top) * innerHeight(p)

/** The pixel width of a bar in a slot, never touching its neighbours: no fatter than `BAR_MAX`, or with `whole` as wide as the slot allows. */
export const barWidth = (slotPx: number, whole = false): number => {
  const gap = whole ? Math.max(BAR_GAP, Math.min(BAR_MAX, slotPx / 8)) : BAR_GAP
  return Math.max(BAR_MIN, Math.min(whole ? slotPx : BAR_MAX, slotPx - gap))
}

/** The index of the bucket under pixel `x`, clamped to the plot. */
export const bucketAt = (x: number, axis: Axis, size: number, p: Plot, count: number): number => {
  if (count <= 0) return -1
  const t = axis.from + ((x - PAD_X) / innerWidth(p)) * (axis.to - axis.from)
  return Math.min(count - 1, Math.max(0, Math.floor((t - axis.from) / size)))
}

const px = (n: number): string => n.toFixed(1)

export type Point = { x: number; y: number }

export type Stroke = { path: string; lone: Point[] }

/** Monotone cubic path through the points in x order: smooth, never overshooting a sample. */
export const smoothPath = (pts: Point[]): string => {
  if (pts.length < 2) return ''
  if (pts.length === 2) return `M${px(pts[0]!.x)},${px(pts[0]!.y)}L${px(pts[1]!.x)},${px(pts[1]!.y)}`
  const n = pts.length
  const d = pts.slice(1).map((p, i) => (p.y - pts[i]!.y) / (p.x - pts[i]!.x || 1))
  const m = pts.map((_, i) => {
    if (i === 0) return d[0]!
    if (i === n - 1) return d[n - 2]!
    const a = d[i - 1]!
    const b = d[i]!
    return a * b <= 0 ? 0 : (3 * (a + b)) / ((2 * b + a) / a + (b + 2 * a) / b)
  })
  let path = `M${px(pts[0]!.x)},${px(pts[0]!.y)}`
  for (let i = 0; i < n - 1; i++) {
    const p = pts[i]!
    const q = pts[i + 1]!
    const h = (q.x - p.x) / 3
    path += `C${px(p.x + h)},${px(p.y + m[i]! * h)},${px(q.x - h)},${px(q.y - m[i + 1]! * h)},${px(q.x)},${px(q.y)}`
  }
  return path
}

/** Joins measured samples at their original positions with a smooth curve, bridging empty intervals. */
export const strokeOf = (points: (Point | null)[]): Stroke => {
  const measured = points.filter((p) => p !== null)
  if (measured.length < 2) return { path: '', lone: measured }
  return { path: smoothPath(measured), lone: [] }
}

export const BAR_RADIUS = 4

/** A column from the baseline `base` up to `y`, square at the baseline and rounded at its data end. */
export const barPath = (x: number, y: number, w: number, base: number): string => {
  const r = Math.max(0, Math.min(BAR_RADIUS, w / 2, base - y))
  return (
    `M${px(x)},${px(base)}V${px(y + r)}Q${px(x)},${px(y)} ${px(x + r)},${px(y)}` +
    `H${px(x + w - r)}Q${px(x + w)},${px(y)} ${px(x + w)},${px(y + r)}V${px(base)}Z`
  )
}
