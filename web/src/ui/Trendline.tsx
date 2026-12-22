import { useMemo, useRef, type CSSProperties } from 'react'
import { strokeOf, type Point } from '../lib/chart/chartKit'
import { lerp, useMorph } from '../lib/chart/useMorph'

export type TrendlineProps = {
  values: (number | null)[]
  mark?: number
  label: string
  tone?: 'neutral' | 'ok' | 'warn' | 'danger'
  kind?: 'line' | 'bars'
  color?: string | undefined
}

const H = 24
const BASE = H - 2
const STUB = 1.5

const measured = (v: number | null): v is number => v !== null && Number.isFinite(v)

/** True when at least one interval has a value, so there is a trend to draw. */
export const hasTrend = (values: TrendlineProps['values']): boolean => values.some(measured)

const readSample = (text: string): number | null => (text === '' ? null : Number(text))

/** Positions measured samples on the original time axis and centers constant series. */
export const trendPoints = (values: TrendlineProps['values']) => {
  const valid = values.filter(measured)
  if (valid.length === 0) return []
  const lo = Math.min(...valid)
  const span = Math.max(...valid) - lo
  return values.map((v, i) =>
    v === null || !Number.isFinite(v)
      ? null
      : {
          x: values.length === 1 ? 50 : (i * 100) / (values.length - 1),
          y: span ? BASE - ((v - lo) / span) * (H - 4) : H / 2,
        },
  )
}

/** One column per interval from zero to the largest value; an interval without data keeps an empty slot. */
export const trendBars = (values: TrendlineProps['values']) => {
  const top = Math.max(0, ...values.filter((v): v is number => v !== null && Number.isFinite(v)))
  const slot = 100 / Math.max(1, values.length)
  const w = Math.max(0.8, slot * 0.62)
  return values.map((v, i) => {
    const x = i * slot + (slot - w) / 2
    if (v === null || !Number.isFinite(v)) return { x, w, h: 0, empty: true }
    return { x, w, h: top ? Math.max(STUB, (v / top) * (BASE - 1)) : STUB, empty: false }
  })
}

const fmt = (n: number): string => n.toFixed(2)

type Points = (Point | null)[]

const heightAt = (points: Points, x: number): number | null => {
  const known = points.filter((p) => p !== null)
  const after = known.findIndex((p) => p.x >= x)
  const b = known[after < 0 ? known.length - 1 : after]
  const a = known[Math.max(0, after - 1)]
  if (!a || !b) return null
  return b.x > a.x && x < b.x ? lerp(a.y, b.y, (x - a.x) / (b.x - a.x)) : b.y
}

/** Where each point of a new trend starts to move: on the line that is on screen, or null when there is none or nothing moves. */
export const trendOrigin = (shown: Points | null, next: Points): Points | null => {
  if (!shown?.some((p) => p !== null)) return null
  const from = next.map((p, i) => {
    if (!p) return null
    const same = shown.length === next.length ? shown[i] : null
    return { x: p.x, y: same?.y ?? heightAt(shown, p.x) ?? p.y }
  })
  return from.every((p, i) => p?.y === next[i]?.y) ? null : from
}

const mixPoints = (from: Points, to: Points, k: number): Points =>
  to.map((p, i) => p && { x: p.x, y: lerp(from[i]?.y ?? p.y, p.y, k) })

const areaOf = (points: Points, path: string): string => {
  const known = points.filter((p) => p !== null)
  const first = known[0]
  const last = known[known.length - 1]
  return first && last ? `${path}L${fmt(last.x)},${H}L${fmt(first.x)},${H}Z` : ''
}

type ShapeProps = Required<Pick<TrendlineProps, 'values' | 'label' | 'tone'>> & {
  mark?: number | undefined
  color?: string | undefined
}

const inColor = (color: string | undefined): CSSProperties | undefined =>
  color ? { ['--spark' as string]: color } : undefined

const SparkBars = ({ values, label, tone, color }: ShapeProps) => {
  const svg = useRef<SVGSVGElement>(null)
  const key = values.join()
  const bars = useMemo(() => trendBars(key ? key.split(',').map(readSample) : []), [key])
  const tops = useMemo<Points>(() => bars.map((b) => (b.empty ? null : { x: b.x, y: BASE - b.h })), [bars])
  useMorph<Points>(tops, {
    origin: trendOrigin,
    mix: mixPoints,
    paint: (now) => {
      const drawn = svg.current?.querySelectorAll('rect')
      now
        .filter((p) => p !== null)
        .forEach((p, i) => {
          drawn?.[i]?.setAttribute('y', fmt(p.y))
          drawn?.[i]?.setAttribute('height', fmt(BASE - p.y))
        })
    },
  })
  return (
    <svg
      ref={svg}
      className={`spark is-bars tone-${tone}`}
      style={inColor(color)}
      viewBox={`0 0 100 ${H}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={label}
    >
      <line className="spark-base" x1={0} x2={100} y1={BASE + 0.5} y2={BASE + 0.5} />
      {bars.map((b, i) =>
        b.empty ? null : (
          <rect
            key={i}
            className="spark-bar"
            x={fmt(b.x)}
            y={fmt(BASE - b.h)}
            width={fmt(b.w)}
            height={fmt(b.h)}
          />
        ),
      )}
    </svg>
  )
}

const SparkLine = ({ values, label, tone, mark, color }: ShapeProps) => {
  const svg = useRef<SVGSVGElement>(null)
  const key = values.join()
  const points = useMemo<Points>(() => trendPoints(key.split(',').map(readSample)), [key])
  useMorph<Points>(points, {
    origin: trendOrigin,
    mix: mixPoints,
    paint: (now) => {
      const { path } = strokeOf(now)
      if (!path) return
      svg.current?.querySelector('path.spark-line')?.setAttribute('d', path)
      svg.current?.querySelector('path.spark-area')?.setAttribute('d', areaOf(now, path))
    },
  })
  const { path, lone } = strokeOf(points)
  const single = lone[0]
  const marker = mark === undefined || single ? null : points[mark]
  return (
    <svg
      ref={svg}
      className={`spark tone-${tone}`}
      style={inColor(color)}
      viewBox={`0 0 100 ${H}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={label}
    >
      {single ? (
        <>
          <line className="spark-base" x1={0} x2={100} y1={BASE + 0.5} y2={BASE + 0.5} />
          <line className="spark-line" x1={single.x} x2={single.x} y1={BASE} y2={single.y} />
        </>
      ) : (
        <>
          <path className="spark-area" d={areaOf(points, path)} />
          <path className="spark-line" d={path} />
        </>
      )}
      {marker ? <line className="spark-mark" x1={marker.x} x2={marker.x} y1={0} y2={H} /> : null}
    </svg>
  )
}

/** A small trend of interval values, as a smooth line with its area or as columns; new values move the marks that are there. `color` is the one of the measure and wins over the tone. */
export const Trendline = ({
  values,
  mark,
  label,
  tone = 'neutral',
  kind = 'line',
  color,
}: TrendlineProps) => {
  if (!hasTrend(values)) return null
  const Shape = kind === 'bars' ? SparkBars : SparkLine
  return <Shape values={values} label={label} tone={tone} mark={mark} color={color} />
}
