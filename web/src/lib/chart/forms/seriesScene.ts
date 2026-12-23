import type { TimeBucket } from '../buckets'
import {
  BAR_GAP,
  barWidth,
  DAY,
  innerWidth,
  niceScale,
  xScale,
  yScale,
  type Axis,
  type AxisKind,
  type Plot,
  type Scale,
} from '../chartKit'
import type { Layer, Scene } from '../scene'
import { measured } from './exact'
import type { Series, SeriesBand, SeriesForm, SeriesLimit } from './types'

/** The key of the band among the legend entries, the layers and the tooltip rows. */
export const BAND = '__band'

/** The least height of a column whose value is not zero, so one failure among hundreds still shows. */
const LEAST = 2

export type SceneInput = {
  axis: Axis
  size: number
  series: readonly Series[]
  form: SeriesForm
  kind: AxisKind
  band?: SeriesBand | undefined
  limit?: SeriesLimit | undefined
  floor?: number | undefined
  off: ReadonlySet<string>
}

/** The buckets an axis is cut into, at least as many as the longest series has values. */
export const bucketsOf = (axis: Axis, size: number, series: readonly Series[]): TimeBucket[] => {
  const count = Math.max(0, Math.round((axis.to - axis.from) / size), ...series.map((s) => s.values.length))
  return Array.from({ length: count }, (_, i) => ({
    start: axis.from + i * size,
    end: axis.from + (i + 1) * size,
  }))
}

const most = (values: readonly (number | null)[]): number =>
  values.reduce<number>((m, v) => (measured(v) ? Math.max(m, v) : m), 0)

const totals = (series: readonly Series[]): number[] => {
  const n = Math.max(0, ...series.map((s) => s.values.length))
  return Array.from({ length: n }, (_, i) =>
    series.reduce((sum, s) => {
      const v = s.values[i]
      return measured(v) ? sum + Math.max(0, v) : sum
    }, 0),
  )
}

/** The value axis of what is switched on, tall enough for the band, for an earlier period and for the limit. */
export const scaleOf = ({ series, form, kind, band, limit, floor, off }: SceneInput): Scale => {
  const on = series.filter((s) => !off.has(s.key))
  const alone = form === 'stack' ? on.filter((s) => s.before) : on
  const stacked = form === 'stack' ? most(totals(on.filter((s) => !s.before))) : 0
  const own = Math.max(stacked, ...alone.map((s) => most(s.values)))
  const wide = band && !off.has(BAND) ? most(band.high) : 0
  return niceScale(Math.max(own, wide, limit?.value ?? 0), kind, floor)
}

/** The pixels one bucket takes on the plot. */
export const slotOf = (axis: Axis, size: number, plot: Plot): number =>
  (innerWidth(plot) * size) / Math.max(1, axis.to - axis.from)

/** The width of one column: a stack fills its slot, bars of several series share it; the column of a whole day is as wide as the day. */
export const columnWidth = (form: SeriesForm, slot: number, sharing: number, whole = false): number =>
  form === 'bars' && sharing > 1
    ? Math.max(2, Math.min(barWidth(slot, whole), (slot - BAR_GAP * 2) / sharing - BAR_GAP))
    : barWidth(slot, whole)

const layerOf = (key: string, as: Layer['as']): Layer & { cap: boolean[] } => ({
  key,
  as,
  t: [],
  x: [],
  lo: [],
  hi: [],
  cap: [],
})

/** Lays the values out in pixels; a series that is switched off lies flat on the baseline, so it can leave by moving. */
export const sceneOf = (
  input: SceneInput,
  buckets: readonly TimeBucket[],
  plot: Plot,
  scale: Scale,
): Scene => {
  const { axis, size, series, form, band, off } = input
  const x = xScale(axis, plot)
  const y = yScale(scale.top, plot)
  const base = y(0)
  const slot = slotOf(axis, size, plot)
  const on = series.filter((s) => !off.has(s.key) && !s.before)
  const w = columnWidth(form, slot, on.length, size >= DAY)
  const below = buckets.map(() => ({ value: 0, edge: base }))
  const layers = series.map((s): Layer => {
    const hidden = off.has(s.key)
    const as = s.before || form === 'line' || form === 'area' ? 'edge' : 'bar'
    const layer = layerOf(s.key, as)
    const place = as === 'bar' && form === 'bars' && on.length > 1 ? on.indexOf(s) - (on.length - 1) / 2 : 0
    const last = on.findLastIndex((o) => o === s)
    buckets.forEach((b, i) => {
      const v = s.values[i]
      if (!measured(v)) return
      layer.t.push(b.start)
      layer.x.push(x(b.start + size / 2) + (hidden ? 0 : place * (w + BAR_GAP)))
      const under = below[i]!
      if (hidden || (as === 'bar' && v <= 0)) {
        const edge = as === 'bar' && form === 'stack' && !hidden ? under.edge : base
        layer.lo.push(edge)
        layer.hi.push(edge)
        layer.cap.push(false)
        return
      }
      if (as === 'edge' || form !== 'stack') {
        layer.lo.push(base)
        layer.hi.push(as === 'bar' ? Math.min(y(v), base - LEAST) : y(v))
        layer.cap.push(true)
        return
      }
      const first = under.edge === base
      const lo = first ? base : Math.min(y(under.value), under.edge) - BAR_GAP
      const hi = Math.min(y(under.value + v), lo - LEAST)
      layer.lo.push(lo)
      layer.hi.push(hi)
      layer.cap.push(!on.slice(last + 1).some((o) => (o.values[i] ?? 0) > 0))
      below[i] = { value: under.value + v, edge: hi }
    })
    return layer
  })
  if (band) layers.unshift(bandLayer(band, buckets, x, y, size, off.has(BAND) ? base : null))
  return { axis, size, plot, base, w, layers }
}

const bandLayer = (
  band: SeriesBand,
  buckets: readonly TimeBucket[],
  x: (t: number) => number,
  y: (v: number) => number,
  size: number,
  flat: number | null,
): Layer => {
  const layer = layerOf(BAND, 'edge')
  buckets.forEach((b, i) => {
    const low = band.low[i]
    const high = band.high[i]
    if (!measured(low) || !measured(high)) return
    layer.t.push(b.start)
    layer.x.push(x(b.start + size / 2))
    layer.lo.push(flat ?? y(low))
    layer.hi.push(flat ?? y(high))
  })
  return layer
}

/** The buckets where a bar chart measured nothing but zero, drawn as a stub so they differ from a gap. */
export const zeroBuckets = (series: readonly Series[], off: ReadonlySet<string>, count: number): number[] => {
  const on = series.filter((s) => !off.has(s.key) && !s.before)
  return Array.from({ length: count }, (_, i) => i).filter((i) => {
    const values = on.map((s) => s.values[i]).filter(measured)
    return values.length > 0 && values.every((v) => v <= 0)
  })
}
