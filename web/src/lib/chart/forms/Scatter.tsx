import { useMemo, useState, type FocusEvent, type KeyboardEvent, type PointerEvent } from 'react'
import { go } from '../../../app/navigate'
import { ChartFrame } from '../ChartFrame'
import {
  axisLabel,
  innerWidth,
  niceScale,
  PAD_X,
  placeTicks,
  yScale,
  type AxisKind,
  type Plot,
} from '../chartKit'
import { crisp } from '../keys'
import { useChartSource } from '../source'
import { textWidth, useFonts } from '../textWidth'
import { useElementSize } from '../useElementSize'
import { ChartTip } from './ChartTip'
import { exact, measured } from './exact'
import { pointNames } from './pointNames'
import { scatterSource } from './sources'
import type { ScatterPoint, ScatterProps } from './types'
import { Vacant } from './Vacant'
import { focusedByKeyboard } from '../../keyboardFocus'
import './forms.css'

/** The most points drawn; past it the largest stay and the rest is counted beside the chart. */
export const SCATTER_MAX = 1500

const NAME_FONT = "11px 'Noto Sans'"
const REACH = 28
const RADIUS = { usual: 5, least: 3, most: 26 }

const radius = (p: ScatterPoint): number =>
  Math.min(RADIUS.most, Math.max(RADIUS.least, p.r !== undefined && measured(p.r) ? p.r : RADIUS.usual))

export type PlacedPoint = { point: ScatterPoint; x: number; y: number; r: number }

/** The placed point nearest to a pixel, no farther than a finger is wide from its edge. */
export const nearest = (points: readonly PlacedPoint[], x: number, y: number): number => {
  let best = -1
  let least = REACH
  points.forEach((p, i) => {
    const d = Math.max(0, Math.hypot(p.x - x, p.y - y) - p.r)
    if (d < least) {
      best = i
      least = d
    }
  })
  return best
}

const across = (top: number, plot: Plot) => (v: number) =>
  PAD_X + (Math.min(Math.max(v, 0), top) / top) * innerWidth(plot)

const numberTicks = (kind: AxisKind, ticks: readonly number[]) =>
  ticks.map((t) => ({ t, label: axisLabel(kind, t), major: false }))

/** One mark per thing by two of its numbers, to find the ones that are both slow and fragile; the nearest mark answers the pointer and the arrow keys walk from left to right. `legend` stands on the line of the horizontal axis. */
export const Scatter = (props: ScatterProps) => {
  const { label, x, y, points, named, legend } = props
  const figure = useChartSource(() => scatterSource(props))
  const [plot, plotRef] = useElementSize()
  const [at, setAt] = useState<string | null>(null)
  const drawn = useMemo(() => {
    const real = points.filter((p) => measured(p.x) && measured(p.y))
    return real.length > SCATTER_MAX
      ? real.toSorted((a, b) => (b.r ?? 0) - (a.r ?? 0)).slice(0, SCATTER_MAX)
      : real
  }, [points])
  const { placed, scale, xs, ticks } = useMemo(() => {
    const top = niceScale(Math.max(0, ...drawn.map((p) => p.y)), y.kind)
    const side = niceScale(Math.max(0, ...drawn.map((p) => p.x)), x.kind)
    const px = across(side.top, plot)
    const py = yScale(top.top, plot)
    return {
      scale: top,
      xs: px,
      ticks: placeTicks(numberTicks(x.kind, side.ticks), px, plot.w),
      placed: drawn
        .map((p): PlacedPoint => ({ point: p, x: px(p.x), y: py(p.y), r: radius(p) }))
        .toSorted((a, b) => a.x - b.x || a.y - b.y),
    }
  }, [drawn, plot, x.kind, y.kind])
  const ready = plot.w > 0 && plot.h > 0
  useFonts()
  const names =
    named && ready
      ? pointNames(
          placed.map((p) => ({ ...p, id: p.point.id, name: p.point.label })),
          plot,
          (name) => textWidth(name, NAME_FONT),
        )
      : []
  const index = placed.findIndex((p) => p.point.id === at)
  const hit = placed[index]
  const told = (p: ScatterPoint): string =>
    `${p.label}. ${x.label} ${exact(x.kind, p.x)}, ${y.label} ${exact(y.kind, p.y)}`

  const read = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    setAt(placed[nearest(placed, e.clientX - box.left, e.clientY - box.top)]?.point.id ?? null)
  }
  const open = (): void => {
    if (hit?.point.to) go(hit.point.to)
  }
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === 'Escape') {
      setAt(null)
      return
    }
    if (e.key === 'Enter' && hit?.point.to) {
      e.preventDefault()
      open()
      return
    }
    const last = placed.length - 1
    const step: Record<string, number> = {
      ArrowRight: Math.min(last, index + 1),
      ArrowUp: Math.min(last, index + 1),
      ArrowLeft: Math.max(0, index - 1),
      ArrowDown: Math.max(0, index - 1),
      Home: 0,
      End: last,
    }
    const next = step[e.key]
    if (next === undefined) return
    e.preventDefault()
    setAt(placed[next]?.point.id ?? null)
  }
  const links = placed.some((p) => p.point.to)
  const plotProps = {
    'aria-label': `${label}, ${placed.length} points. Arrow keys read each point${links ? ', Enter opens it' : ''}.`,
    className: `chart-plot${hit?.point.to ? ' is-pickable' : ''}`,
    onPointerMove: read,
    onPointerDown: read,
    onPointerLeave: () => setAt(null),
    onClick: open,
    onKeyDown: keys,
    onFocus: (e: FocusEvent<HTMLDivElement>) => {
      if (focusedByKeyboard(e.currentTarget)) setAt(placed[0]?.point.id ?? null)
    },
    onBlur: () => setAt(null),
  }
  return (
    <figure className="ch ch-scatter" ref={figure}>
      <p className="ch-axis-name">{y.label}</p>
      <ChartFrame
        size={plot}
        plotRef={plotRef}
        ready={ready}
        scale={scale}
        y={yScale(scale.top, plot)}
        yLabel={(t) => axisLabel(y.kind, t)}
        ticks={ticks}
        live={hit ? told(hit.point) : ''}
        plotProps={plotProps}
        overlay={
          hit ? (
            <ChartTip
              x={hit.x}
              y={hit.y > plot.h / 2 ? hit.y - hit.r : hit.y + hit.r}
              plot={plot}
              title={hit.point.label}
              rows={[
                { key: 'y', label: y.label, value: exact(y.kind, hit.point.y) },
                { key: 'x', label: x.label, value: exact(x.kind, hit.point.x) },
              ]}
            />
          ) : (
            <Vacant when={placed.length === 0}>No data in this range</Vacant>
          )
        }
      >
        {hit ? (
          <g className="ch-guides">
            <line x1={xs(0)} x2={hit.x} y1={crisp(hit.y)} y2={crisp(hit.y)} />
            <line x1={crisp(hit.x)} x2={crisp(hit.x)} y1={hit.y} y2={yScale(scale.top, plot)(0)} />
          </g>
        ) : null}
        {placed
          .toSorted((a, b) => b.r - a.r)
          .map((p) => (
            <circle
              key={p.point.id}
              className={`ch-point${at === p.point.id ? ' is-at' : ''}`}
              r={p.r}
              style={{
                fill: p.point.color,
                transform: `translate(${p.x.toFixed(1)}px, ${p.y.toFixed(1)}px)`,
              }}
            />
          ))}
        {names.map((n) => (
          <text key={n.id} className="ch-point-name" x={n.x.toFixed(1)} y={n.y.toFixed(1)}>
            {n.name}
          </text>
        ))}
      </ChartFrame>
      <div className="ch-axis-name is-x">
        {legend}
        {points.length > drawn.length ? (
          <span className="ch-more">{`${points.length - drawn.length} smaller points not drawn`}</span>
        ) : null}
        <span className="ch-axis-end">{x.label}</span>
      </div>
    </figure>
  )
}
