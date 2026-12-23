import type { HTMLAttributes, ReactNode, Ref } from 'react'
import { crisp } from './keys'
import type { Placed, Scale } from './chartKit'
import type { Size } from './useElementSize'
import './chart.css'

export type ChartFrameProps = {
  size: Size
  plotRef: Ref<HTMLDivElement>
  ready: boolean
  scale: Scale
  y: (v: number) => number
  yLabel: (v: number) => string
  ticks: Placed[]
  live?: string
  plotProps: HTMLAttributes<HTMLDivElement>
  overlay?: ReactNode
  names?: ReactNode
  children?: ReactNode
}

/** The shared frame of a time-axis chart: value ticks, an interactive plot with gridlines and time ticks, and the time labels; the marks are its children, `names` stand at the right of the plot. */
export const ChartFrame = ({
  size,
  plotRef,
  ready,
  scale,
  y,
  yLabel,
  ticks,
  live,
  plotProps,
  overlay,
  names,
  children,
}: ChartFrameProps) => {
  const base = y(0)
  return (
    <div className="chart-frame">
      <div className="chart-y" aria-hidden>
        {ready
          ? scale.ticks.map((t) => (
              <span
                key={t}
                className="chart-ytick mono"
                style={{ transform: `translateY(calc(${y(t)}px - 50%))` }}
              >
                {yLabel(t)}
              </span>
            ))
          : null}
      </div>
      <div ref={plotRef} className="chart-plot" role="group" tabIndex={0} {...plotProps}>
        {ready ? (
          <svg
            className="chart-svg"
            width={size.w}
            height={size.h}
            viewBox={`0 0 ${size.w} ${size.h}`}
            preserveAspectRatio="none"
            aria-hidden
          >
            {scale.ticks.map((t) => (
              <line
                key={t}
                className={t === 0 ? 'chart-base' : 'chart-grid'}
                x1={0}
                x2={size.w}
                y1={0}
                y2={0}
                style={{ transform: `translateY(${crisp(y(t))}px)` }}
              />
            ))}
            {ticks.map((t) => (
              <line
                key={t.t}
                className="chart-tick"
                x1={crisp(t.x)}
                x2={crisp(t.x)}
                y1={crisp(base)}
                y2={crisp(base) + 4}
              />
            ))}
            {children}
          </svg>
        ) : null}
        {ready ? overlay : null}
        {live === undefined ? null : (
          <span className="visually-hidden" aria-live="polite">
            {live}
          </span>
        )}
      </div>
      {names}
      <div className="chart-x" aria-hidden>
        {ready
          ? ticks.map((t) => (
              <span
                key={t.t}
                className={`chart-xtick mono${t.major ? ' is-major' : ''}`}
                style={{ insetInlineStart: `${t.left}px` }}
              >
                {t.label}
              </span>
            ))
          : null}
      </div>
    </div>
  )
}
