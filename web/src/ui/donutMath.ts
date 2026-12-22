import type { Tone } from './Badge'

export type ShareDatum = { key: string; label: string; value: number; tone?: Tone }

export type ShareSlice<T extends ShareDatum = ShareDatum> = {
  datum: T | null
  key: string
  label: string
  value: number
  other: boolean
  color: string
  tenths: number
  start: number
  end: number
}

export type ShareLayout<T extends ShareDatum = ShareDatum> = { total: number; slices: ShareSlice<T>[] }

/** The most segments drawn before the tail folds into "Other". */
export const MAX_SEGMENTS = 6

/** The smallest sweep, in degrees, a non-zero segment is drawn with. */
export const MIN_ANGLE = 4

const VIZ_COUNT = 8

const clean = (v: number): number => (Number.isFinite(v) && v > 0 ? v : 0)

/** Shares in tenths of a percent that add up to exactly 1000, by the largest remainder. */
export const tenthsOf = (values: readonly number[]): number[] => {
  const total = values.reduce((a, b) => a + b, 0)
  if (total <= 0) return values.map(() => 0)
  const raw = values.map((v) => (v / total) * 1000)
  const out = raw.map(Math.floor)
  let left = 1000 - out.reduce((a, b) => a + b, 0)
  const order = raw
    .map((r, i) => ({ i, frac: r - Math.floor(r) }))
    .toSorted((a, b) => b.frac - a.frac || a.i - b.i)
  for (const { i } of order) {
    if (left <= 0) break
    out[i] = (out[i] ?? 0) + 1
    left -= 1
  }
  return out
}

/** Sweeps in degrees that add up to 360, with every non-zero segment at least `min` wide. */
export const anglesOf = (values: readonly number[], min = MIN_ANGLE): number[] => {
  const total = values.reduce((a, b) => a + b, 0)
  if (total <= 0) return values.map(() => 0)
  const raw = values.map((v) => (v / total) * 360)
  const small = raw.map((a) => a > 0 && a < min)
  const fixed = small.filter(Boolean).length * min
  const big = raw.reduce((sum, a, i) => (small[i] ? sum : sum + a), 0)
  const scale = big > 0 ? (360 - fixed) / big : 0
  return raw.map((a, i) => (small[i] ? min : a * scale))
}

/** Segments ready to draw: zero and invalid values dropped, largest first unless `inOrder` keeps the order of `data`, the tail past `max` folded into one "Other", percentages that sum to 100 and angles that sum to 360. */
export const layoutShares = <T extends ShareDatum>(
  data: readonly T[],
  max = MAX_SEGMENTS,
  inOrder = false,
): ShareLayout<T> => {
  const live = data
    .map((d) => ({ d, v: clean(d.value) }))
    .filter((x) => x.v > 0)
    .toSorted((a, b) => (inOrder ? 0 : b.v - a.v))
  const total = live.reduce((s, x) => s + x.v, 0)
  const head = live.length > max ? live.slice(0, max - 1) : live
  const tail = live.length > max ? live.slice(max - 1) : []
  const rows = head.map((x, i) => ({
    datum: x.d as T | null,
    key: x.d.key,
    label: x.d.label,
    value: x.v,
    other: false,
    color: x.d.tone ?? `viz-${(i % VIZ_COUNT) + 1}`,
  }))
  if (tail.length > 0)
    rows.push({
      datum: null,
      key: '__other',
      label: 'Other',
      value: tail.reduce((s, x) => s + x.v, 0),
      other: true,
      color: 'neutral',
    })
  const values = rows.map((r) => r.value)
  const tenths = tenthsOf(values)
  const angles = anglesOf(values)
  let at = 0
  const slices = rows.map((r, i) => {
    const sweep = angles[i] ?? 0
    const slice: ShareSlice<T> = Object.assign({}, r, { tenths: tenths[i] ?? 0, start: at, end: at + sweep })
    at += sweep
    return slice
  })
  return { total, slices }
}

/** A share in tenths of a percent as text: whole numbers from 10%, one decimal below. */
export const shareText = (tenths: number): string => {
  const p = tenths / 10
  return `${p >= 10 ? Math.round(p) : Number(p.toFixed(1))}%`
}

/** The SVG path of one ring arc, from `start` to `end` degrees clockwise from twelve o'clock. */
export const arcPath = (start: number, end: number, r: number, c: number): string => {
  const at = (deg: number) => {
    const rad = ((deg - 90) * Math.PI) / 180
    return `${(c + r * Math.cos(rad)).toFixed(3)} ${(c + r * Math.sin(rad)).toFixed(3)}`
  }
  const sweep = end - start
  return `M${at(start)}A${r} ${r} 0 ${sweep > 180 ? 1 : 0} 1 ${at(end)}`
}

/** The one-sentence summary a screen reader hears for the whole chart. */
export const summaryOf = (label: string, layout: ShareLayout, unit: (v: number) => string): string =>
  layout.total === 0
    ? `${label}: no data`
    : `${label}: ${layout.slices.map((s) => `${s.label} ${unit(s.value)} (${shareText(s.tenths)})`).join(', ')}`
