import { useMemo, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { usePrefs } from '../../lib/prefs'
import {
  barPath,
  barWidth,
  bucketAt,
  innerHeight,
  innerWidth,
  niceScale,
  placeTicks,
  timeTicks,
  xScale,
  yScale,
} from '../trends/chartKit'
import { useElementSize } from '../trends/useElementSize'
import {
  bucketRange,
  bucketSpoken,
  countTick,
  errorsLabel,
  formatCount,
  linesLabel,
  spanLabel,
  type Bucket,
} from './derive'

const GAP = 2
const MIN_BAR = 2

const crisp = (v: number): number => Math.round(v) + 0.5

const lastWithData = (buckets: Bucket[]): number => {
  for (let i = buckets.length - 1; i >= 0; i--) if ((buckets[i]?.total ?? 0) > 0) return i
  return Math.max(0, buckets.length - 1)
}

const Readout = ({ active, size, zone }: { active: Bucket | null; size: number; zone: string }) =>
  active === null ? (
    <p className="lh-readout">
      <span className="lh-hint">{`Each bar covers ${spanLabel(size)}. Hover, tap or press the arrow keys to read one.`}</span>
    </p>
  ) : (
    <p className="lh-readout">
      <span className="lh-range">{bucketRange(active, zone)}</span>
      <strong className="lh-count mono">{linesLabel(active.total)}</strong>
      <span className="lh-split mono">
        {active.errors > 0
          ? `${errorsLabel(active.errors)}, ${formatCount(active.total - active.errors)} other`
          : 'no errors'}
      </span>
    </p>
  )

/** Matching lines per bucket on a time axis: errors stacked at the base, a count axis, and a readout line above the plot that follows the pointer, a tap or the arrow keys. */
export const Histogram = ({ buckets }: { buckets: Bucket[] }) => {
  const { timezone: zone } = usePrefs()
  const [plot, plotRef] = useElementSize()
  const [hover, setHover] = useState<number | null>(null)
  const count = buckets.length
  const first = buckets[0]
  const last = buckets[count - 1]
  const frame = useMemo(() => ({ from: first?.from ?? 0, to: last?.to ?? 1 }), [first, last])
  const size = count > 0 ? (frame.to - frame.from) / count : 1
  const ready = plot.w > 0 && plot.h > 0 && count > 0
  const peak = Math.max(0, ...buckets.map((b) => b.total))
  const errors = buckets.reduce((n, b) => n + b.errors, 0)
  const lines = buckets.reduce((n, b) => n + b.total, 0)
  const scale = useMemo(() => niceScale(peak, 'count'), [peak])
  const geometry = useMemo(() => {
    const xs = xScale(frame, plot)
    const ys = yScale(scale.top, plot)
    const slot = innerWidth(plot) / Math.max(1, count)
    const ticks = placeTicks(timeTicks(frame.from, frame.to, innerWidth(plot), zone), xs, plot.w)
    return { xs, ys, base: ys(0), slot, ticks }
  }, [frame, plot, scale.top, count, zone])
  const { xs, ys, base, slot, ticks } = geometry
  const shown = hover !== null && hover < count ? hover : null
  const active = shown === null ? null : (buckets[shown] ?? null)
  const centre = (b: Bucket): number => xs(b.from + size / 2)

  const pick = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    const i = bucketAt(e.clientX - box.left, frame, size, plot, count)
    setHover(i < 0 ? null : i)
  }
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    const here = shown ?? lastWithData(buckets)
    if (e.key === 'Escape') {
      setHover(null)
      return
    }
    const next =
      e.key === 'ArrowLeft'
        ? Math.max(0, here - 1)
        : e.key === 'ArrowRight'
          ? Math.min(count - 1, here + 1)
          : e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? count - 1
              : null
    if (next === null) return
    e.preventDefault()
    setHover(next)
  }

  const barW = barWidth(slot)
  return (
    <figure className="lh">
      <Readout active={active} size={size} zone={zone} />
      <div className="lh-frame">
        <div className="lh-y" aria-hidden>
          {ready
            ? scale.ticks.map((t) => (
                <span key={t} className="lh-ytick mono" style={{ insetBlockStart: `${ys(t)}px` }}>
                  {countTick(t)}
                </span>
              ))
            : null}
        </div>
        <div
          ref={plotRef}
          className="lh-plot"
          role="group"
          tabIndex={0}
          aria-label={`${linesLabel(lines)} matching over time. Arrow keys read each bar.`}
          onPointerMove={pick}
          onPointerDown={pick}
          onPointerLeave={(e) => {
            if (e.pointerType === 'mouse') setHover(null)
          }}
          onKeyDown={keys}
          onFocus={(e) => {
            if (e.currentTarget.matches(':focus-visible')) setHover(lastWithData(buckets))
          }}
          onBlur={() => setHover(null)}
        >
          {ready ? (
            <svg
              className="lh-svg"
              width={plot.w}
              height={plot.h}
              viewBox={`0 0 ${plot.w} ${plot.h}`}
              aria-hidden
            >
              {scale.ticks.map((t) => (
                <line
                  key={t}
                  className={t === 0 ? 'lh-base' : 'lh-grid'}
                  x1={0}
                  x2={plot.w}
                  y1={crisp(ys(t))}
                  y2={crisp(ys(t))}
                />
              ))}
              {ticks.map((t) => (
                <line
                  key={t.t}
                  className="lh-tick"
                  x1={crisp(t.x)}
                  x2={crisp(t.x)}
                  y1={crisp(base)}
                  y2={crisp(base) + 4}
                />
              ))}
              {active !== null ? (
                <rect
                  className="lh-band"
                  x={centre(active) - slot / 2}
                  y={ys(scale.top)}
                  width={slot}
                  height={innerHeight(plot)}
                />
              ) : null}
              <g className="lh-bars">
                {buckets.map((b, i) => {
                  const x = centre(b) - barW / 2
                  if (b.total === 0)
                    return (
                      <rect
                        key={i}
                        className="lh-zero"
                        x={x}
                        y={base - MIN_BAR}
                        width={barW}
                        height={MIN_BAR}
                      />
                    )
                  const top = Math.min(ys(b.total), base - MIN_BAR)
                  const errH = b.errors > 0 ? Math.max(MIN_BAR, base - ys(b.errors)) : 0
                  const okBase = base - errH - (errH > 0 ? GAP : 0)
                  const hasOk = b.total > b.errors && okBase - top >= 1
                  return (
                    <g key={i} className={shown === i ? 'lh-col is-hover' : 'lh-col'}>
                      {errH > 0 && !hasOk ? (
                        <path className="lh-err" d={barPath(x, Math.min(top, base - errH), barW, base)} />
                      ) : null}
                      {errH > 0 && hasOk ? (
                        <rect className="lh-err" x={x} y={base - errH} width={barW} height={errH} />
                      ) : null}
                      {hasOk ? <path className="lh-ok" d={barPath(x, top, barW, okBase)} /> : null}
                    </g>
                  )
                })}
              </g>
            </svg>
          ) : null}
          <span className="visually-hidden" aria-live="polite">
            {active === null ? '' : bucketSpoken(active, zone)}
          </span>
        </div>
        <div className="lh-x" aria-hidden>
          {ready
            ? ticks.map((t) => (
                <span
                  key={t.t}
                  className={`lh-xtick mono${t.major ? ' is-major' : ''}`}
                  style={{ insetInlineStart: `${t.left}px` }}
                >
                  {t.label}
                </span>
              ))
            : null}
        </div>
      </div>
      <p className="lh-keys">
        {errors > 0 ? (
          <>
            <span className="lh-key">
              <i className="lh-swatch is-ok" aria-hidden />
              Other lines
            </span>
            <span className="lh-key">
              <i className="lh-swatch is-err" aria-hidden />
              Errors
            </span>
          </>
        ) : null}
      </p>
    </figure>
  )
}
