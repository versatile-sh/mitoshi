import { useId, useMemo, useRef, type FocusEvent, type KeyboardEvent, type PointerEvent } from 'react'
import { usePrefs } from '../../prefs'
import type { TimeBucket } from '../buckets'
import { ChartFrame } from '../ChartFrame'
import {
  axisLabel,
  bucketAt,
  bucketTitle,
  DAY,
  innerHeight,
  innerWidth,
  PAD_X,
  placeTicks,
  SPARSE_POINTS,
  slotTicks,
  timeTicks,
  xScale,
  yScale,
  type AxisKind,
  type Plot,
} from '../chartKit'
import { axisKey, pointAt, readingOn, release, useReading } from '../crosshair'
import { crisp, lastIndexWith, stepTarget } from '../keys'
import {
  areaPath,
  columnsPath,
  dotsPath,
  linePath,
  mixScene,
  sceneOrigin,
  type Layer,
  type Scene,
} from '../scene'
import { useChartSource } from '../source'
import { useElementSize } from '../useElementSize'
import { useMorph } from '../useMorph'
import { ChartTip, type Swatch, type TipRow } from './ChartTip'
import { exact, measured } from './exact'
import { Legend, useSwitched, type LegendEntry } from './Legend'
import { lineEnds, PITCH } from './lineEnds'
import { LineNames } from './LineNames'
import { LimitLine, TimeMarks } from './Reference'
import { BAND, bucketsOf, scaleOf, sceneOf, slotOf, zeroBuckets } from './seriesScene'
import { marksIn, seriesSource } from './sources'
import type { Series, SeriesForm, TimeSeriesProps } from './types'
import { Vacant } from './Vacant'
import { focusedByKeyboard } from '../../keyboardFocus'
import './forms.css'

type Part = 'band' | 'wash' | 'line' | 'dots' | 'bars' | 'before'

const parts: Record<SeriesForm, Part[]> = {
  line: ['line', 'dots'],
  area: ['wash', 'line', 'dots'],
  bars: ['bars'],
  stack: ['bars'],
}

const usual: Record<SeriesForm, Swatch> = { line: 'line', area: 'line', bars: 'bar', stack: 'bar' }

const swatchOf = (s: Series, form: SeriesForm): Swatch => (s.before ? 'before' : usual[form])

/** The value a line ends with. */
const endOf = (kind: AxisKind, { values }: Series): string | undefined => {
  const last = values.findLast(measured)
  return measured(last) ? exact(kind, last) : undefined
}

/** What is off the plot: what the reader switched off, and the earlier period of it. */
const goneOf = (series: readonly Series[], off: ReadonlySet<string>): ReadonlySet<string> =>
  off.size === 0
    ? off
    : new Set([...off, ...series.filter((s) => s.of !== undefined && off.has(s.of)).map((s) => s.key)])

/** The most points of a line of the scene: every point has its mark when none has many, and only the last one otherwise. */
const mostPoints = (scene: Scene): number => Math.max(0, ...scene.layers.map((l) => l.x.length))

const draw = (part: Part, l: Layer, w: number, most: number): string => {
  switch (part) {
    case 'bars':
      return columnsPath(l, w)
    case 'dots':
      return dotsPath(l, (i, n) => most <= SPARSE_POINTS || i === n - 1)
    case 'line':
      return linePath(l)
    case 'before':
      return l.x.length === 1 ? dotsPath(l, () => true) : linePath(l)
    default:
      return areaPath(l)
  }
}

type Reader = Pick<TimeSeriesProps, 'form' | 'kind' | 'band' | 'marks' | 'limit' | 'note'> & {
  series: readonly Series[]
  buckets: readonly TimeBucket[]
}

const rowsAt = ({ series, band, kind, form, limit }: Reader, i: number): TipRow[] => {
  const rows = series.flatMap((s): TipRow[] => {
    const v = s.values[i]
    return measured(v)
      ? [{ key: s.key, label: s.label, value: exact(kind, v), color: s.color, swatch: swatchOf(s, form) }]
      : []
  })
  const low = band?.low[i]
  const high = band?.high[i]
  if (band && measured(low) && measured(high))
    rows.push({
      key: BAND,
      label: band.top ?? band.label,
      value: band.top === undefined ? `${exact(kind, low)} to ${exact(kind, high)}` : exact(kind, high),
      color: series[0]?.color ?? 'var(--accent)',
      swatch: 'band',
    })
  if (limit && rows.length > 0)
    rows.push({ key: '__limit', label: limit.label, value: exact(kind, limit.value) })
  return rows
}

const noteAt = (r: Reader, i: number, vacant: boolean): string =>
  [marksIn(r.marks, r.buckets[i]!), r.note?.(i) ?? (vacant ? 'No data in this interval' : '')]
    .filter(Boolean)
    .join('. ')

const spokenAt = (title: string, rows: readonly TipRow[], note: string): string =>
  [title, rows.map((row) => `${row.label} ${row.value}`).join(', '), note].filter(Boolean).join('. ')

type LayerProps = {
  axis: string
  owner: string
  scene: Scene
  slot: number
  bars: boolean
  tops: ReadonlyMap<string, Layer>
  reader: Reader
  size: number
  zone: string
}

const centreOf = (scene: Scene, b: TimeBucket): number =>
  xScale(scene.axis, scene.plot)(b.start + scene.size / 2)

const Under = ({ axis, owner, scene, slot, bars, reader }: LayerProps) => {
  const { index } = useReading(axis, owner)
  const b = index === null ? undefined : reader.buckets[index]
  if (!b || !bars) return null
  return (
    <rect
      className="chart-band"
      x={0}
      width={slot}
      y={scene.base - innerHeight(scene.plot)}
      height={innerHeight(scene.plot)}
      style={{ transform: `translateX(${centreOf(scene, b) - slot / 2}px)` }}
    />
  )
}

const Over = ({ axis, owner, scene, bars, tops, reader }: LayerProps) => {
  const { index } = useReading(axis, owner)
  const b = index === null ? undefined : reader.buckets[index]
  if (!b || bars) return null
  return (
    <g className="ch-cross" style={{ transform: `translateX(${centreOf(scene, b)}px)` }}>
      <line x1={0} x2={0} y1={scene.base - innerHeight(scene.plot)} y2={scene.base} />
      {reader.series.map((s) => {
        const layer = tops.get(s.key)
        const at = layer ? layer.t.indexOf(b.start) : -1
        return layer && at >= 0 ? (
          <circle key={s.key} r={4.5} style={{ fill: s.color, transform: `translateY(${layer.hi[at]}px)` }} />
        ) : null
      })}
    </g>
  )
}

const Reading = ({ axis, owner, scene, reader, size, zone }: LayerProps) => {
  const { index, mine } = useReading(axis, owner)
  const b = index === null || !mine ? undefined : reader.buckets[index]
  if (!b || index === null) return <span className="visually-hidden" aria-live="polite" />
  const title = bucketTitle(b.start, b.end, size, zone)
  const rows = rowsAt(reader, index)
  const note = noteAt(reader, index, rows.length === 0)
  return (
    <>
      <span className="visually-hidden" aria-live="polite">
        {spokenAt(title, rows, note)}
      </span>
      <ChartTip x={centreOf(scene, b)} plot={scene.plot} title={title} rows={rows} note={note} />
    </>
  )
}

/** Values over time as lines, areas, bars or a stack, with an optional band, limit and events: one legend, or the names of the lines at their ends, to switch series, one crosshair shared by the charts of a page on the same axis, and a move from the old shape to the new one when the data changes. */
export const TimeSeries = (props: TimeSeriesProps) => {
  const { label, axis, size, series, form, kind, band, limit, marks, named, floor, note, picked, onPick } =
    props
  const { timezone: zone } = usePrefs()
  const owner = useId()
  const [plot, plotRef] = useElementSize()
  const paths = useRef(new Map<string, SVGPathElement>())
  const entries = useMemo<LegendEntry[]>(
    () => [
      ...series
        .filter((s) => !named || !s.before)
        .map((s) => ({
          key: s.key,
          label: s.label,
          color: s.color,
          as: swatchOf(s, form),
          total: named ? endOf(kind, s) : s.total,
          tip: s.tip,
        })),
      ...(band
        ? [{ key: BAND, label: band.label, color: series[0]?.color ?? 'var(--accent)', as: 'band' as const }]
        : []),
    ],
    [series, band, form, named, kind],
  )
  const switched = useSwitched(entries.map((e) => e.key))
  const off = useMemo(() => goneOf(series, switched.off), [series, switched.off])
  const { buckets, scale, scene, slot } = useMemo(() => {
    const input = { axis, size, series, form, kind, band, limit, floor, off }
    const cut = bucketsOf(axis, size, series)
    const top = scaleOf(input)
    const px = slotOf(axis, size, plot)
    return {
      buckets: cut,
      scale: top,
      slot: px,
      scene: sceneOf(input, cut, plot, top),
    }
  }, [axis, size, series, form, kind, band, limit, floor, off, plot])
  const figure = useChartSource(() => seriesSource(props, buckets))
  const ticks = useMemo(() => {
    const wide = innerWidth(plot)
    const at = size >= DAY ? slotTicks(axis, size, wide, zone) : timeTicks(axis.from, axis.to, wide, zone)
    return placeTicks(at, xScale(axis, plot), plot.w)
  }, [axis, size, plot, zone])
  const ready = plot.w > 0 && plot.h > 0 && buckets.length > 0
  const earlier = new Set(series.filter((s) => s.before).map((s) => s.key))
  const partsOf = (l: Layer): Part[] =>
    l.key === BAND ? ['band'] : earlier.has(l.key) ? ['before'] : parts[form]

  useMorph(scene, {
    origin: (shown, next) => (ready && shown?.plot.w ? sceneOrigin(shown, next) : null),
    mix: mixScene,
    paint: (now) => {
      const most = mostPoints(now)
      for (const l of now.layers)
        for (const part of partsOf(l))
          paths.current.get(`${part}/${l.key}`)?.setAttribute('d', draw(part, l, now.w, most))
    },
  })

  const onAxis = axisKey(axis, size)
  const visible = series.filter((s) => !off.has(s.key))
  const reader: Reader = {
    form,
    kind,
    limit,
    marks,
    note,
    band: off.has(BAND) ? undefined : band,
    series: visible,
    buckets,
  }
  const latest = (): number =>
    lastIndexWith(buckets.length, (i) => visible.some((s) => measured(s.values[i])))
  const read = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    const i = bucketAt(e.clientX - box.left, axis, size, plot, buckets.length)
    if (i >= 0) pointAt(onAxis, i, owner)
  }
  const pick = (i: number | null): void => {
    const b = i === null ? undefined : buckets[i]
    if (b) onPick?.(b)
  }
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    const here = readingOn(onAxis)
    if (e.key === 'Escape') {
      release(owner)
      return
    }
    if (onPick && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault()
      pick(here)
      return
    }
    const next = stepTarget(e.key, here ?? latest(), buckets.length)
    if (next === null) return
    e.preventDefault()
    pointAt(onAxis, next, owner)
  }
  const plotProps = {
    'aria-label': `${label}. Arrow keys read each interval${onPick ? ', Enter picks it' : ''}.`,
    className: `chart-plot${onPick ? ' is-pickable' : ''}`,
    onPointerMove: read,
    onPointerDown: read,
    onPointerLeave: () => release(owner),
    onClick: () => pick(readingOn(onAxis)),
    onKeyDown: keys,
    onFocus: (e: FocusEvent<HTMLDivElement>) => {
      if (focusedByKeyboard(e.currentTarget)) pointAt(onAxis, latest(), owner)
    },
    onBlur: () => release(owner),
  }
  const layer: LayerProps = {
    axis: onAxis,
    owner,
    scene,
    slot,
    size,
    zone,
    reader,
    bars: usual[form] === 'bar',
    tops: new Map(scene.layers.map((l) => [l.key, l])),
  }
  const colors = new Map([...entries, ...series].map((e) => [e.key, e.color]))
  const lines = named ? series.filter((s) => !s.before) : []
  const ends = ready ? lineEnds(lines, { axis, size, plot, scale }) : []
  const most = mostPoints(scene)
  const keep = (id: string) => (el: SVGPathElement | null) => {
    if (el) paths.current.set(id, el)
    else paths.current.delete(id)
  }
  return (
    <figure
      className={`ch${named ? ' is-named' : ''}`}
      data-form={form}
      ref={figure}
      {...(named ? { style: { ['--names' as string]: `${lines.length * PITCH}px` } } : {})}
    >
      {entries.length > 1 && !named ? <Legend label={label} entries={entries} {...switched} /> : null}
      <ChartFrame
        size={plot}
        plotRef={plotRef}
        ready={ready}
        scale={scale}
        y={yScale(scale.top, plot)}
        yLabel={(t) => axisLabel(kind, t, scale.ticks[1])}
        ticks={ticks}
        plotProps={plotProps}
        names={named ? <LineNames label={label} entries={entries} ends={ends} {...switched} /> : null}
        overlay={
          <>
            <Vacant when={!series.some((s) => s.values.some(measured))}>No data in this range</Vacant>
            <Reading {...layer} />
          </>
        }
      >
        {picked ? <Picked scene={scene} picked={picked} plot={plot} /> : null}
        <Under {...layer} />
        {ends.map((e) =>
          off.has(e.key) ? null : (
            <path
              key={`${e.key}/${e.lead}`}
              className="ch-lead"
              d={e.lead}
              style={{ ['--c' as string]: e.color }}
            />
          ),
        )}
        <svg className="ch-marks" width={plot.w} height={plot.h}>
          <g className="ch-rise" style={{ transformOrigin: `0 ${scene.base}px` }}>
            {scene.layers.map((l) => (
              <g
                key={l.key}
                className={`ch-layer${off.has(l.key) ? ' is-off' : ''}`}
                style={{ ['--c' as string]: colors.get(l.key) ?? 'var(--accent)' }}
              >
                {partsOf(l).map((part) => (
                  <path
                    key={part}
                    ref={keep(`${part}/${l.key}`)}
                    className={`ch-${part}`}
                    d={draw(part, l, scene.w, most)}
                  />
                ))}
              </g>
            ))}
            {usual[form] === 'bar'
              ? zeroBuckets(series, off, buckets.length).map((i) => (
                  <rect
                    key={i}
                    className="ch-zero"
                    x={centreOf(scene, buckets[i]!) - scene.w / 2}
                    y={scene.base - 2}
                    width={scene.w}
                    height={2}
                  />
                ))
              : null}
          </g>
        </svg>
        {limit ? <LimitLine limit={limit} kind={kind} scene={scene} top={scale.top} /> : null}
        {marks ? <TimeMarks marks={marks} scene={scene} /> : null}
        <Over {...layer} />
      </ChartFrame>
    </figure>
  )
}

const Picked = ({ scene, picked, plot }: { scene: Scene; picked: TimeBucket; plot: Plot }) => {
  const x = xScale(scene.axis, plot)
  const from = Math.max(PAD_X, x(picked.start))
  const to = Math.min(PAD_X + innerWidth(plot), x(picked.end))
  if (to <= from) return null
  return (
    <g className="ch-picked">
      <rect x={from} y={scene.base - innerHeight(plot)} width={to - from} height={innerHeight(plot)} />
      <line x1={from} x2={to} y1={crisp(scene.base)} y2={crisp(scene.base)} />
    </g>
  )
}
