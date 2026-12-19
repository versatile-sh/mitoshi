import { useMemo, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { usePrefs } from '../../lib/prefs'
import {
  axisLabel,
  barPath,
  barWidth,
  bucketAt,
  bucketTitle,
  innerHeight,
  innerWidth,
  niceScale,
  placeTicks,
  SPARSE_POINTS,
  strokeOf,
  timeTicks,
  xScale,
  yScale,
  type AxisKind,
  type Point,
} from './chartKit'
import type { Bucket, Frame } from './derive'
import { useElementSize } from './useElementSize'
import './trends.css'

export type SeriesTone = 'p50' | 'p95' | 'queue' | 'failed' | 'cost' | 'count'

export type Series = {
  id: string
  kind: 'line' | 'bar'
  tone: SeriesTone
  label: string
  values: (number | null)[]
  format: (v: number) => string
  dashed?: boolean
  previous?: boolean
}

export type ChartProps = {
  label: string
  frame: Frame
  series: Series[]
  axis: AxisKind
  floor?: number
  detail?: (b: Bucket) => string | null
  vacant?: (b: Bucket) => string
}

export type Key = {
  tone: SeriesTone
  label: string
  kind?: 'line' | 'bar'
  dashed?: boolean
  previous?: boolean
  value?: string
}

/** The legend of a chart: one swatch per series that mirrors its mark, with an optional figure beside the name. */
export const ChartKey = ({ items }: { items: Key[] }) => (
  <span className="tc-keys">
    {items.map((k) => (
      <span key={k.label} className="tc-key">
        <i
          className={`tc-swatch tone-${k.tone}${k.kind === 'bar' ? ' is-bar' : ''}${k.dashed ? ' is-dashed' : ''}${k.previous ? ' is-previous' : ''}`}
          aria-hidden
        />
        {k.label}
        {k.value ? <span className="tc-key-value">{k.value}</span> : null}
      </span>
    ))}
  </span>
)

const crisp = (v: number): number => Math.round(v) + 0.5

const nonNull = (v: number | null | undefined): v is number => typeof v === 'number'

const lastWithData = (series: Series[], count: number): number => {
  for (let i = count - 1; i >= 0; i--) if (series.some((s) => nonNull(s.values[i]))) return i
  return Math.max(0, count - 1)
}

/** A bucketed time series drawn to scale in pixels: labelled gridlines from zero, bars capped in width, lines with markers, a crosshair and a tooltip with exact values. */
export const Chart = ({ label, frame, series, axis, floor = 0, detail, vacant }: ChartProps) => {
  const { timezone: zone } = usePrefs()
  const [plot, plotRef] = useElementSize()
  const [hover, setHover] = useState<number | null>(null)
  const { buckets, sizeMs } = frame
  const ready = plot.w > 0 && plot.h > 0 && buckets.length > 0

  const peak = Math.max(0, ...series.flatMap((s) => s.values.filter(nonNull)))
  const scale = useMemo(() => niceScale(peak, axis, floor), [peak, axis, floor])
  const geometry = useMemo(() => {
    const xs = xScale(frame, plot)
    const ys = yScale(scale.top, plot)
    const base = ys(0)
    const slot = (innerWidth(plot) * sizeMs) / Math.max(1, frame.to - frame.from)
    const ticks = placeTicks(timeTicks(frame.from, frame.to, innerWidth(plot), zone), xs, plot.w)
    return { xs, ys, base, slot, ticks }
  }, [frame, plot, scale.top, sizeMs, zone])
  const { xs, ys, base, slot, ticks } = geometry

  const shown = hover !== null && hover < buckets.length ? hover : null
  const at = shown ?? 0
  const active = shown === null ? null : (buckets[shown] ?? null)
  const centre = (b: Bucket): number => xs(b.start + sizeMs / 2)
  const hasLine = series.some((s) => s.kind === 'line')

  const pick = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    const i = bucketAt(e.clientX - box.left, frame, sizeMs, plot, buckets.length)
    setHover(i < 0 ? null : i)
  }
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    const n = buckets.length
    const here = shown ?? lastWithData(series, n)
    const next =
      e.key === 'ArrowLeft'
        ? Math.max(0, here - 1)
        : e.key === 'ArrowRight'
          ? Math.min(n - 1, here + 1)
          : e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? n - 1
              : null
    if (e.key === 'Escape') {
      setHover(null)
      return
    }
    if (next === null) return
    e.preventDefault()
    setHover(next)
  }

  const spoken =
    active === null
      ? ''
      : `${bucketTitle(active.start, active.end, sizeMs, zone)}. ${series
          .map((s) => {
            const v = s.values[at]
            return nonNull(v) ? `${s.label} ${s.format(v)}` : `${s.label} none`
          })
          .join(', ')}`

  return (
    <figure className="tc">
      <div className="tc-frame">
        <div className="tc-y" aria-hidden>
          {ready
            ? scale.ticks.map((t) => (
                <span key={t} className="tc-ytick mono" style={{ insetBlockStart: `${ys(t)}px` }}>
                  {axisLabel(axis, t)}
                </span>
              ))
            : null}
        </div>
        <div
          ref={plotRef}
          className="tc-plot"
          role="group"
          tabIndex={0}
          aria-label={`${label}. Arrow keys read each interval.`}
          onPointerMove={pick}
          onPointerDown={pick}
          onPointerLeave={() => setHover(null)}
          onKeyDown={keys}
          onFocus={(e) => {
            if (e.currentTarget.matches(':focus-visible')) setHover(lastWithData(series, buckets.length))
          }}
          onBlur={() => setHover(null)}
        >
          {ready ? (
            <svg
              className="tc-svg"
              width={plot.w}
              height={plot.h}
              viewBox={`0 0 ${plot.w} ${plot.h}`}
              aria-hidden
            >
              {scale.ticks.map((t) => (
                <line
                  key={t}
                  className={t === 0 ? 'tc-base' : 'tc-grid'}
                  x1={0}
                  x2={plot.w}
                  y1={crisp(ys(t))}
                  y2={crisp(ys(t))}
                />
              ))}
              {ticks.map((t) => (
                <line
                  key={t.t}
                  className="tc-tick"
                  x1={crisp(t.x)}
                  x2={crisp(t.x)}
                  y1={crisp(base)}
                  y2={crisp(base) + 4}
                />
              ))}
              {active !== null && !hasLine ? (
                <rect
                  className="tc-band"
                  x={centre(active) - slot / 2}
                  y={ys(scale.top)}
                  width={slot}
                  height={innerHeight(plot)}
                />
              ) : null}
              {series.map((s) =>
                s.kind === 'bar' ? (
                  <g key={s.id} className={`tc-bars tone-${s.tone}`}>
                    {buckets.map((b, i) => {
                      const v = s.values[i]
                      if (!nonNull(v)) return null
                      const w = barWidth(slot)
                      const x = centre(b) - w / 2
                      return v <= 0 ? (
                        <rect key={b.start} className="tc-zero" x={x} y={base - 2} width={w} height={2} />
                      ) : (
                        <path
                          key={b.start}
                          className={`tc-bar${shown === i ? ' is-hover' : ''}`}
                          d={barPath(x, Math.min(ys(v), base - 2), w, base)}
                        />
                      )
                    })}
                  </g>
                ) : (
                  <LineMarks
                    key={s.id}
                    s={s}
                    points={buckets.map((b, i) => {
                      const v = s.values[i]
                      return nonNull(v) ? { x: centre(b), y: ys(v) } : null
                    })}
                  />
                ),
              )}
              {active !== null && hasLine ? (
                <g className="tc-cross" style={{ transform: `translateX(${centre(active)}px)` }}>
                  <line x1={0} x2={0} y1={ys(scale.top)} y2={base} />
                  {series
                    .filter((s) => s.kind === 'line')
                    .map((s) => {
                      const v = s.values[at]
                      return nonNull(v) ? (
                        <circle
                          key={s.id}
                          className={`tc-dot tone-${s.tone}${s.previous ? ' is-previous' : ''}`}
                          cx={0}
                          cy={ys(v)}
                          r={4}
                        />
                      ) : null
                    })}
                </g>
              ) : null}
            </svg>
          ) : null}
          {ready && active !== null ? (
            <div
              className={`tc-tip${centre(active) > plot.w / 2 ? ' is-flip' : ''}`}
              style={{ insetInlineStart: `${centre(active)}px` }}
            >
              <p className="tc-tip-title">{bucketTitle(active.start, active.end, sizeMs, zone)}</p>
              {series.some((s) => nonNull(s.values[at])) ? (
                <ul className="tc-tip-rows">
                  {series.map((s) => {
                    const v = s.values[at]
                    return nonNull(v) ? (
                      <li key={s.id}>
                        <i
                          className={`tc-swatch tone-${s.tone}${s.kind === 'bar' ? ' is-bar' : ''}${s.dashed ? ' is-dashed' : ''}${s.previous ? ' is-previous' : ''}`}
                          aria-hidden
                        />
                        <strong className="mono">{s.format(v)}</strong>
                        <span>{s.label}</span>
                      </li>
                    ) : null
                  })}
                </ul>
              ) : (
                <p className="tc-tip-note">{vacant ? vacant(active) : 'No data in this interval'}</p>
              )}
              {detail && detail(active) ? <p className="tc-tip-note">{detail(active)}</p> : null}
            </div>
          ) : null}
          <span className="visually-hidden" aria-live="polite">
            {spoken}
          </span>
        </div>
        <div className="tc-x" aria-hidden>
          {ready
            ? ticks.map((t) => (
                <span
                  key={t.t}
                  className={`tc-xtick mono${t.major ? ' is-major' : ''}`}
                  style={{ insetInlineStart: `${t.left}px` }}
                >
                  {t.label}
                </span>
              ))
            : null}
        </div>
      </div>
    </figure>
  )
}

const LineMarks = ({ s, points }: { s: Series; points: (Point | null)[] }) => {
  const { path, lone } = strokeOf(points)
  const filled = points.filter((p): p is Point => p !== null)
  const marks = s.previous ? [] : filled.length <= SPARSE_POINTS ? filled : lone
  return (
    <g className={`tc-line-group tone-${s.tone}${s.previous ? ' is-previous' : ''}`}>
      {path ? <path className={`tc-line${s.dashed ? ' is-dashed' : ''}`} d={path} /> : null}
      {marks.map((p) => (
        <circle key={`${p.x}`} className="tc-dot" cx={p.x} cy={p.y} r={4} />
      ))}
    </g>
  )
}
