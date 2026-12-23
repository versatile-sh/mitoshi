import { useMemo, useRef, useState, type FocusEvent, type KeyboardEvent, type PointerEvent } from 'react'
import { ChartFrame } from '../ChartFrame'
import { axisLabel, innerHeight, innerWidth, niceScale, PAD_X, placeTicks, yScale } from '../chartKit'
import { stepTarget } from '../keys'
import { columnsPath, mixScene, sceneOrigin, type Layer, type Scene } from '../scene'
import { useChartSource } from '../source'
import { useElementSize } from '../useElementSize'
import { useMorph } from '../useMorph'
import { ChartTip } from './ChartTip'
import { exact } from './exact'
import { namedEdges } from './grid'
import { histogramSource } from './sources'
import type { HistogramBin, HistogramProps } from './types'
import { Vacant } from './Vacant'
import { focusedByKeyboard } from '../../keyboardFocus'
import './forms.css'

const GAP = 2
const WIDEST = 44
const LEAST = 2
const USUAL = 'var(--accent)'

const colorsOf = (bins: readonly HistogramBin[]): string[] => [...new Set(bins.map((b) => b.color ?? USUAL))]

/** How many of the measured things fall in each span of a value, the shape an average hides; hover, tap or the arrow keys read a span with its share of the whole. */
export const Histogram = (props: HistogramProps) => {
  const { label, kind, bins } = props
  const figure = useChartSource(() => histogramSource(props))
  const [plot, plotRef] = useElementSize()
  const [at, setAt] = useState<number | null>(null)
  const paths = useRef(new Map<string, SVGPathElement>())
  const count = bins.length
  const slot = innerWidth(plot) / Math.max(1, count)
  const total = bins.reduce((n, b) => n + b.count, 0)
  const { scale, scene } = useMemo(() => {
    const top = niceScale(Math.max(0, ...bins.map((b) => b.count)), 'count')
    const y = yScale(top.top, plot)
    const base = y(0)
    const step = innerWidth(plot) / Math.max(1, bins.length)
    const layers = colorsOf(bins).map((color): Layer => {
      const own = bins
        .map((b, i) => ({ b, i }))
        .filter(({ b }) => (b.color ?? USUAL) === color && b.count > 0)
      return {
        key: color,
        as: 'bar',
        t: own.map(({ i }) => i),
        x: own.map(({ i }) => PAD_X + (i + 0.5) * step),
        lo: own.map(() => base),
        hi: own.map(({ b }) => Math.min(y(b.count), base - LEAST)),
      }
    })
    const w = Math.min(WIDEST, Math.max(1, step - GAP))
    const drawn: Scene = { axis: { from: 0, to: bins.length }, size: bins.length, plot, base, w, layers }
    return { scale: top, scene: drawn }
  }, [bins, plot])
  const ticks = useMemo(() => {
    const end = bins[count - 1]?.to
    const edges = [...bins.map((b) => b.from), ...(end === undefined ? [] : [end])]
    const labels = edges.map((v) => (Number.isFinite(v) ? axisLabel(kind, v) : 'more'))
    return placeTicks(
      namedEdges(labels, slot, end === Infinity).map((i) => ({ t: i, label: labels[i]!, major: false })),
      (i) => PAD_X + i * slot,
      plot.w,
    )
  }, [bins, count, kind, slot, plot.w])
  const ready = plot.w > 0 && plot.h > 0 && count > 0

  useMorph(scene, {
    origin: (shown, next) => (ready && shown?.plot.w ? sceneOrigin(shown, next) : null),
    mix: mixScene,
    paint: (now) => {
      for (const l of now.layers) paths.current.get(l.key)?.setAttribute('d', columnsPath(l, now.w))
    },
  })

  const bin = at === null ? undefined : bins[at]
  const span = (b: HistogramBin): string =>
    Number.isFinite(b.to)
      ? `${exact(kind, b.from)} to ${exact(kind, b.to)}`
      : `${exact(kind, b.from)} or more`
  const share = (b: HistogramBin): string =>
    `${exact('percent', total > 0 ? (b.count / total) * 100 : 0)} of all`
  const read = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    setAt(Math.min(count - 1, Math.max(0, Math.floor((e.clientX - box.left - PAD_X) / slot))))
  }
  const fullest = (): number =>
    bins.reduce((best, b, i) => (b.count > (bins[best]?.count ?? 0) ? i : best), 0)
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === 'Escape') {
      setAt(null)
      return
    }
    const next = stepTarget(e.key, at ?? fullest(), count)
    if (next === null) return
    e.preventDefault()
    setAt(next)
  }
  const plotProps = {
    'aria-label': `${label}. Arrow keys read each span.`,
    onPointerMove: read,
    onPointerDown: read,
    onPointerLeave: () => setAt(null),
    onKeyDown: keys,
    onFocus: (e: FocusEvent<HTMLDivElement>) => {
      if (focusedByKeyboard(e.currentTarget)) setAt(fullest())
    },
    onBlur: () => setAt(null),
  }
  const middle = at === null ? 0 : PAD_X + (at + 0.5) * slot
  return (
    <figure className="ch ch-histogram" ref={figure}>
      <ChartFrame
        size={plot}
        plotRef={plotRef}
        ready={ready}
        scale={scale}
        y={yScale(scale.top, plot)}
        yLabel={(t) => axisLabel('count', t)}
        ticks={ticks}
        live={bin ? `${span(bin)}. ${exact('count', bin.count)}, ${share(bin)}` : ''}
        plotProps={plotProps}
        overlay={
          bin ? (
            <ChartTip
              x={middle}
              plot={plot}
              title={span(bin)}
              rows={[
                {
                  key: 'n',
                  label: share(bin),
                  value: exact('count', bin.count),
                  color: bin.color ?? USUAL,
                  swatch: 'bar',
                },
              ]}
            />
          ) : (
            <Vacant when={total === 0}>No data in this range</Vacant>
          )
        }
      >
        {bin ? (
          <rect
            className="chart-band"
            x={0}
            width={slot}
            y={scene.base - innerHeight(plot)}
            height={innerHeight(plot)}
            style={{ transform: `translateX(${middle - slot / 2}px)` }}
          />
        ) : null}
        <svg className="ch-marks" width={plot.w} height={plot.h}>
          <g className="ch-rise" style={{ transformOrigin: `0 ${scene.base}px` }}>
            {scene.layers.map((l) => (
              <path
                key={l.key}
                ref={(el) => {
                  if (el) paths.current.set(l.key, el)
                  else paths.current.delete(l.key)
                }}
                className="ch-bars"
                style={{ ['--c' as string]: l.key }}
                d={columnsPath(l, scene.w)}
              />
            ))}
          </g>
        </svg>
      </ChartFrame>
    </figure>
  )
}
