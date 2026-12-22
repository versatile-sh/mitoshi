import { BAR_RADIUS, barPath, innerWidth, smoothPath, type Axis, type Plot, type Point } from './chartKit'
import { lerp } from './useMorph'

/** The measured buckets of one drawn layer in pixels: start time, centre, bottom and top.
 * An `edge` is a line or the outline of an area, a `bar` a column; `cap` tells which columns end round. */
export type Layer = {
  key: string
  as: 'edge' | 'bar'
  t: number[]
  x: number[]
  lo: number[]
  hi: number[]
  cap?: boolean[]
}

/** Everything a chart draws from its values, with the axis and the plot it was laid out for; `w` is the width of a column. */
export type Scene = { axis: Axis; size: number; plot: Plot; base: number; w: number; layers: Layer[] }

const sameNumbers = (a: readonly number[], b: readonly number[]): boolean =>
  a.length === b.length && a.every((v, i) => Math.abs(v - (b[i] ?? 0)) < 0.05)

const sameLayer = (a: Layer | undefined, b: Layer): boolean =>
  a !== undefined && sameNumbers(a.x, b.x) && sameNumbers(a.lo, b.lo) && sameNumbers(a.hi, b.hi)

const between = (xs: readonly number[], ys: readonly number[], x: number): number => {
  const last = xs.length - 1
  if (x <= (xs[0] ?? 0)) return ys[0] ?? 0
  if (x >= (xs[last] ?? 0)) return ys[last] ?? 0
  const i = xs.findIndex((v) => v >= x)
  const a = xs[i - 1] ?? 0
  const b = xs[i] ?? 0
  return lerp(ys[i - 1] ?? 0, ys[i] ?? 0, b === a ? 1 : (x - a) / (b - a))
}

const flat = (to: Layer, base: number): Layer => {
  const ground = to.x.map(() => base)
  return { ...to, lo: ground, hi: ground }
}

const byTime = (from: Scene, was: Layer, to: Scene, layer: Layer): Layer => {
  const at = new Map(was.t.map((t, i) => [t, i]))
  const span = Math.max(1, to.axis.to - to.axis.from)
  const drift = (innerWidth(to.plot) * (to.axis.from - from.axis.from)) / span
  const known = (t: number): boolean => t >= from.axis.from && t < from.axis.to
  const x = layer.t.map((t, i) => {
    const j = at.get(t)
    return j === undefined ? (layer.x[i] ?? 0) + drift : (was.x[j] ?? 0)
  })
  const start = (own: number[], old: number[]): number[] =>
    layer.t.map((t, i) => {
      const j = at.get(t)
      if (j !== undefined) return old[j] ?? 0
      if (!known(t)) return own[i] ?? 0
      return layer.as === 'bar' ? to.base : between(was.x, old, x[i] ?? 0)
    })
  return { ...layer, x, lo: start(layer.lo, was.lo), hi: start(layer.hi, was.hi) }
}

const byShape = (was: Layer, layer: Layer): Layer => ({
  ...layer,
  lo: layer.x.map((x) => between(was.x, was.lo, x)),
  hi: layer.x.map((x) => between(was.x, was.hi, x)),
})

/** Where the move to `next` starts: buckets the last scene knew keep their place in time, another bucket size keeps the outline, a new layer grows from the baseline.
 * Null when nothing moves or only the box of the chart changed. */
export const sceneOrigin = (shown: Scene | null, next: Scene): Scene | null => {
  if (next.layers.every((l) => l.x.length === 0)) return null
  if (shown && (shown.plot.w !== next.plot.w || shown.plot.h !== next.plot.h)) return null
  const aligned =
    shown !== null &&
    shown.size === next.size &&
    Math.abs(shown.axis.from - next.axis.from) < shown.axis.to - shown.axis.from
  const layers = next.layers.map((l) => {
    const was = shown?.layers.find((o) => o.key === l.key)
    if (!shown || !was || was.x.length === 0) return flat(l, next.base)
    return aligned ? byTime(shown, was, next, l) : byShape(was, l)
  })
  if (layers.every((l, i) => sameLayer(l, next.layers[i]!))) return null
  return { ...next, w: shown && aligned ? shown.w : next.w, layers }
}

const mixed = (a: number[], b: number[], k: number): number[] => b.map((v, i) => lerp(a[i] ?? v, v, k))

/** The scene a fraction `k` of the way from its origin. */
export const mixScene = (from: Scene, to: Scene, k: number): Scene => ({
  ...to,
  w: lerp(from.w, to.w, k),
  layers: to.layers.map((l, i) => {
    const o = from.layers[i] ?? l
    return { ...l, x: mixed(o.x, l.x, k), lo: mixed(o.lo, l.lo, k), hi: mixed(o.hi, l.hi, k) }
  }),
})

const px = (n: number): string => n.toFixed(1)

const top = (l: Layer): Point[] => l.x.map((x, i) => ({ x, y: l.hi[i] ?? 0 }))

const block = (x: number, y: number, w: number, base: number): string =>
  `M${px(x)},${px(base)}V${px(y)}H${px(x + w)}V${px(base)}Z`

const DOT = BAR_RADIUS

const dot = (x: number, y: number): string =>
  `M${px(x - DOT)},${px(y)}a${DOT},${DOT} 0 1,0 ${DOT * 2},0a${DOT},${DOT} 0 1,0 ${-DOT * 2},0Z`

/** The upper edge of a layer as one smooth line; a single point has none. */
export const linePath = (l: Layer): string => smoothPath(top(l))

/** The surface between the upper and the lower edge of a layer. */
export const areaPath = (l: Layer): string => {
  if (l.x.length < 2) return ''
  const under = l.x.map((x, i) => ({ x, y: l.lo[i] ?? 0 })).toReversed()
  return `${smoothPath(top(l))}${smoothPath(under).replace('M', 'L')}Z`
}

/** The columns of a layer, `w` wide: rounded where the layer caps them, square elsewhere. */
export const columnsPath = (l: Layer, w: number): string =>
  l.x
    .map((x, i) => {
      const hi = l.hi[i] ?? 0
      const lo = l.lo[i] ?? 0
      if (lo - hi < 0.1) return ''
      return l.cap?.[i] === false ? block(x - w / 2, hi, w, lo) : barPath(x - w / 2, hi, w, lo)
    })
    .join('')

/** A round marker on each point of a layer that `has` one. */
export const dotsPath = (l: Layer, has: (i: number, count: number) => boolean): string =>
  l.x.map((x, i) => (has(i, l.x.length) ? dot(x, l.hi[i] ?? 0) : '')).join('')
