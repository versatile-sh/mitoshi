import type { Bucket } from './derive'

export type SeriesTone = 'p50' | 'p95' | 'queue' | 'failed' | 'cost' | 'count'

export type Series = {
  id: string
  kind: 'line' | 'bar'
  tone: SeriesTone
  values: (number | null)[]
  dashed?: boolean
}

export type ChartProps = {
  label: string
  buckets: Bucket[]
  series: Series[]
  max: number
  sizeMs: number
  format: (v: number) => string
  tip: (b: Bucket) => string
  counts?: number[]
  keys?: { tone: SeriesTone; label: string }[]
}

const STEP = 10
const PLOT = 100
const COUNT_BAND = 22

const DAY = 86_400_000

const stamp = (ms: number, sizeMs: number): string =>
  new Date(ms).toLocaleString(
    undefined,
    sizeMs >= DAY
      ? { month: 'short', day: 'numeric' }
      : { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' },
  )

const linePath = (values: (number | null)[], max: number, top: number, height: number): string => {
  let d = ''
  let open = false
  values.forEach((v, i) => {
    if (v === null) {
      open = false
      return
    }
    const x = i * STEP + STEP / 2
    const y = top + height - (Math.min(v, max) / max) * height
    const alone = (values[i - 1] ?? null) === null && (values[i + 1] ?? null) === null
    d += alone ? `M${x - 2},${y}L${x + 2},${y}` : `${open ? 'L' : 'M'}${x},${y}`
    open = !alone
  })
  return d
}

/** A bucketed time series drawn as lines and bars on one shared scale, with an optional run-count strip under it. */
export const Chart = ({ label, buckets, series, max, sizeMs, format, tip, counts, keys }: ChartProps) => {
  const width = Math.max(1, buckets.length) * STEP
  const band = counts ? COUNT_BAND : 0
  const top = 4
  const height = PLOT - band - top - (counts ? 4 : 0)
  const peak = Math.max(1, ...(counts ?? [1]))
  const scale = max > 0 ? max : 1
  const first = buckets[0]
  const last = buckets[buckets.length - 1]
  return (
    <figure className="tc">
      <div className="tc-plot">
        <svg
          viewBox={`0 0 ${width} ${PLOT}`}
          preserveAspectRatio="none"
          role="img"
          aria-label={label}
          className="tc-svg"
        >
          <line className="tc-grid" x1={0} x2={width} y1={top} y2={top} />
          <line className="tc-grid" x1={0} x2={width} y1={top + height / 2} y2={top + height / 2} />
          <line className="tc-grid" x1={0} x2={width} y1={top + height} y2={top + height} />
          {counts
            ? counts.map((n, i) => {
                const h = n === 0 ? 0 : Math.max(1.5, (n / peak) * band)
                return (
                  <rect
                    key={buckets[i]?.start ?? i}
                    className="tc-count"
                    x={i * STEP + 2}
                    y={PLOT - h}
                    width={STEP - 4}
                    height={h}
                  />
                )
              })
            : null}
          {series.map((s) =>
            s.kind === 'bar' ? (
              <g key={s.id} className={`tc-bars tone-${s.tone}`}>
                {s.values.map((v, i) => {
                  if (v === null || v <= 0) return null
                  const h = Math.max(1.5, (Math.min(v, scale) / scale) * height)
                  return (
                    <rect
                      key={buckets[i]?.start ?? i}
                      className="tc-bar"
                      x={i * STEP + 1.5}
                      y={top + height - h}
                      width={STEP - 3}
                      height={h}
                    />
                  )
                })}
              </g>
            ) : (
              <path
                key={s.id}
                className={`tc-line tone-${s.tone}${s.dashed ? ' is-dashed' : ''}`}
                d={linePath(s.values, scale, top, height)}
              />
            ),
          )}
          {buckets.map((b, i) => (
            <rect key={b.start} className="tc-hit" x={i * STEP} y={0} width={STEP} height={PLOT}>
              <title>{tip(b)}</title>
            </rect>
          ))}
        </svg>
        <span className="tc-max mono">{format(scale)}</span>
      </div>
      <figcaption className="tc-axis mono">
        <span>{first ? stamp(first.start, sizeMs) : ''}</span>
        {keys ? (
          <span className="tc-keys">
            {keys.map((k) => (
              <span key={k.label} className="tc-key">
                <i className={`tc-swatch tone-${k.tone}`} aria-hidden />
                {k.label}
              </span>
            ))}
          </span>
        ) : null}
        <span>{last ? stamp(last.start, sizeMs) : ''}</span>
      </figcaption>
    </figure>
  )
}

export const bucketTime = (b: Bucket, sizeMs: number): string => stamp(b.start, sizeMs)
