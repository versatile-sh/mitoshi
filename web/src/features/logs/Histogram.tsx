import { focusedByKeyboard } from '../../lib/keyboardFocus'
import { useMemo, useState, type FocusEvent, type KeyboardEvent, type PointerEvent } from 'react'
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
} from '../../lib/chart/chartKit'
import { ChartFrame } from '../../lib/chart/ChartFrame'
import { lastIndexWith, stepTarget } from '../../lib/chart/keys'
import { useChartSource } from '../../lib/chart/source'
import { useElementSize } from '../../lib/chart/useElementSize'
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

const lastWithData = (buckets: Bucket[]): number =>
  lastIndexWith(buckets.length, (i) => (buckets[i]?.total ?? 0) > 0)

const Readout = ({ active, size, zone }: { active: Bucket | null; size: number; zone: string }) =>
  active === null ? (
    <p className="chart-readout">
      <span className="chart-readout-note">{`Each bar covers ${spanLabel(size)}. Hover, tap or press the arrow keys to read one.`}</span>
    </p>
  ) : (
    <p className="chart-readout">
      <span className="chart-readout-range">{bucketRange(active, zone)}</span>
      <strong className="chart-readout-figure mono">{linesLabel(active.total)}</strong>
      <span className="chart-readout-note mono">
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
  const frame = useMemo(() => ({ from: first?.start ?? 0, to: last?.end ?? 1 }), [first, last])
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
  const centre = (b: Bucket): number => xs(b.start + size / 2)

  const pick = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    const i = bucketAt(e.clientX - box.left, frame, size, plot, count)
    setHover(i < 0 ? null : i)
  }
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === 'Escape') {
      setHover(null)
      return
    }
    const next = stepTarget(e.key, shown ?? lastWithData(buckets), count)
    if (next === null) return
    e.preventDefault()
    setHover(next)
  }

  const figure = useChartSource(() => ({
    label: 'Matching lines over time',
    columns: [
      { label: 'From', kind: 'time' },
      { label: 'To', kind: 'time' },
      { label: 'Lines', kind: 'count' },
      { label: 'Errors', kind: 'count' },
    ],
    rows: buckets.map((b) => [b.start, b.start + size, b.total, b.errors]),
  }))

  const barW = barWidth(slot)
  const plotProps = {
    'aria-label': `${linesLabel(lines)} matching over time. Arrow keys read each bar.`,
    onPointerMove: pick,
    onPointerDown: pick,
    onPointerLeave: (e: PointerEvent<HTMLElement>) => {
      if (e.pointerType === 'mouse') setHover(null)
    },
    onKeyDown: keys,
    onFocus: (e: FocusEvent<HTMLDivElement>) => {
      if (focusedByKeyboard(e.currentTarget)) setHover(lastWithData(buckets))
    },
    onBlur: () => setHover(null),
  }
  return (
    <figure ref={figure} className="lh">
      <Readout active={active} size={size} zone={zone} />
      <ChartFrame
        size={plot}
        plotRef={plotRef}
        ready={ready}
        scale={scale}
        y={ys}
        yLabel={countTick}
        ticks={ticks}
        live={active === null ? '' : bucketSpoken(active, zone)}
        plotProps={plotProps}
      >
        {active !== null ? (
          <rect
            className="chart-band"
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
                <rect key={i} className="lh-zero" x={x} y={base - MIN_BAR} width={barW} height={MIN_BAR} />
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
      </ChartFrame>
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
