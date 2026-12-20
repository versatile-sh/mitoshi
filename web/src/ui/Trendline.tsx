import { strokeOf } from '../lib/chart/chartKit'

export type TrendlineProps = {
  values: (number | null)[]
  mark?: number
  label: string
  tone?: 'neutral' | 'ok' | 'warn' | 'danger'
  kind?: 'line' | 'bars'
}

const H = 24
const BASE = H - 2
const STUB = 1.5

/** Positions measured samples on the original time axis and centers constant series. */
export const trendPoints = (values: TrendlineProps['values']) => {
  const valid = values.filter((v): v is number => v !== null && Number.isFinite(v))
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

/** A small trend of interval values, as a smooth line with its area or as columns. */
export const Trendline = ({ values, mark, label, tone = 'neutral', kind = 'line' }: TrendlineProps) => {
  if (kind === 'bars') {
    const bars = trendBars(values)
    if (!bars.some((b) => !b.empty)) return null
    return (
      <svg
        className={`spark is-bars tone-${tone}`}
        viewBox={`0 0 100 ${H}`}
        preserveAspectRatio="none"
        role="img"
        aria-label={label}
      >
        <line className="spark-base" x1={0} x2={100} y1={BASE + 0.5} y2={BASE + 0.5} />
        {bars.map((b, i) =>
          b.empty ? null : (
            <rect key={i} className="spark-bar" x={fmt(b.x)} y={fmt(BASE - b.h)} width={fmt(b.w)} height={fmt(b.h)} />
          ),
        )}
      </svg>
    )
  }
  const points = trendPoints(values)
  if (!points.length) return null
  const { path, lone } = strokeOf(points)
  const single = lone[0]
  const marker = mark === undefined || single ? null : points[mark]
  const measured = points.filter((p) => p !== null)
  const first = measured[0]
  const last = measured[measured.length - 1]
  return (
    <svg
      className={`spark tone-${tone}`}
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
          {first && last ? (
            <path className="spark-area" d={`${path}L${fmt(last.x)},${H}L${fmt(first.x)},${H}Z`} />
          ) : null}
          <path className="spark-line" d={path} />
        </>
      )}
      {marker ? <line className="spark-mark" x1={marker.x} x2={marker.x} y1={0} y2={H} /> : null}
    </svg>
  )
}
