import {
  useId,
  useMemo,
  useRef,
  useState,
  type FocusEvent,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
  type RefObject,
} from 'react'
import { go } from '../app/navigate'
import { useChartSource } from '../lib/chart/source'
import { lerp, useMorph } from '../lib/chart/useMorph'
import { placeholder } from './crossfade'
import { arcPath, layoutShares, shareText, summaryOf, type ShareDatum, type ShareSlice } from './donutMath'
import { RouteLink } from './RouteLink'
import { Tooltip } from './Tooltip'

export type DonutDatum = ShareDatum & { to?: string; onNavigate?: () => void; detail?: string }

export type DonutProps = {
  data: readonly DonutDatum[]
  label: string
  unit?: string
  format?: (value: number) => string
  emptyLabel?: string
  total?: ReactNode
}

const R = 38
const C = 50
const GAP = 1.2

const plainCount = (v: number): string => String(Math.round(v))

const plain = (e: MouseEvent): boolean =>
  e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey

type Active = string | null

type Sweep = { key: string; start: number; end: number }

const planOf = (slices: readonly Sweep[]): string =>
  slices.map((s) => `${s.start}|${s.end}|${s.key}`).join('\n')

const readPlan = (plan: string): Sweep[] =>
  (plan ? plan.split('\n') : []).map((line) => {
    const [start = '', end = '', ...key] = line.split('|')
    return { key: key.join('|'), start: Number(start), end: Number(end) }
  })

const drawnArc = (s: Sweep): string => {
  const gap = s.end - s.start <= GAP * 2 ? 0 : GAP
  return arcPath(s.start + gap / 2, Math.max(s.start + gap / 2, s.end - gap / 2), R, C)
}

const sameSweeps = (a: readonly Sweep[], b: readonly Sweep[]): boolean =>
  a.length === b.length &&
  a.every((s, i) => s.key === b[i]!.key && s.start === b[i]!.start && s.end === b[i]!.end)

/** Where the arcs of a ring start to move: from the top when it first opens, from the arc of the same name after that; an arc that is new opens where it stands. */
export const sweepOrigin = (shown: readonly Sweep[] | null, next: readonly Sweep[]): Sweep[] | null => {
  if (next.length < 2 || (shown && sameSweeps(shown, next))) return null
  if (!shown) return next.map((s) => ({ key: s.key, start: 0, end: 0 }))
  const was = new Map(shown.map((s) => [s.key, s]))
  return next.map((s) => was.get(s.key) ?? { key: s.key, start: s.start, end: s.start })
}

const mixSweeps = (from: readonly Sweep[], to: readonly Sweep[], k: number): Sweep[] =>
  to.map((s, i) => ({
    key: s.key,
    start: lerp(from[i]?.start ?? s.start, s.start, k),
    end: lerp(from[i]?.end ?? s.end, s.end, k),
  }))

const Arc = ({
  slice,
  alone,
  active,
  onActive,
}: {
  slice: ShareSlice<DonutDatum>
  alone: boolean
  active: Active
  onActive: (key: Active) => void
}) => {
  const dim = active !== null && active !== slice.key
  const className = `donut-arc seg-${slice.color}${active === slice.key ? ' is-active' : ''}${dim ? ' is-dim' : ''}`
  const shape = alone ? (
    <circle className={className} cx={C} cy={C} r={R} />
  ) : (
    <path className={className} d={drawnArc(slice)} />
  )
  const to = slice.datum?.to
  const onNavigate = slice.datum?.onNavigate
  return (
    <g
      onPointerEnter={() => onActive(slice.key)}
      onPointerLeave={() => onActive(null)}
      {...(to
        ? {
            className: 'donut-hit',
            onClick: (e: MouseEvent<SVGGElement>) => {
              onNavigate?.()
              if (plain(e)) go(to)
            },
          }
        : {})}
    >
      {shape}
    </g>
  )
}

const LegendRow = ({
  slice,
  format,
  active,
  onActive,
}: {
  slice: ShareSlice<DonutDatum>
  format: (v: number) => string
  active: Active
  onActive: (key: Active) => void
}) => {
  const d = slice.datum
  const body = (
    <>
      <span className={`donut-swatch seg-${slice.color}`} aria-hidden />
      <span className="donut-name">{slice.label}</span>
      <span className="donut-value mono">{format(slice.value)}</span>
      <span className="donut-pct mono">{shareText(slice.tenths)}</span>
    </>
  )
  const state = active === slice.key ? 'is-active' : active !== null ? 'is-dim' : ''
  const tip = `${slice.label}: ${format(slice.value)}, ${shareText(slice.tenths)}`
  return (
    <li className={`donut-row ${state}`}>
      <Tooltip title={tip} {...(d?.detail ? { description: d.detail } : {})} placement="above" align="start">
        {(bind) => {
          const shared = {
            onPointerEnter: (e: PointerEvent<HTMLElement>) => {
              onActive(slice.key)
              bind.onPointerEnter(e)
            },
            onPointerLeave: () => {
              onActive(null)
              bind.onPointerLeave()
            },
            onFocus: (e: FocusEvent<HTMLElement>) => {
              onActive(slice.key)
              bind.onFocus(e)
            },
            onBlur: () => {
              onActive(null)
              bind.onBlur()
            },
            'aria-describedby': bind['aria-describedby'],
          }
          return d?.to ? (
            <RouteLink
              to={d.to}
              className="donut-line"
              {...(d.onNavigate ? { onNavigate: d.onNavigate } : {})}
              {...shared}
            >
              {body}
            </RouteLink>
          ) : (
            <span className="donut-line" tabIndex={0} {...shared}>
              {body}
            </span>
          )
        }}
      </Tooltip>
    </li>
  )
}

const useSweep = (ring: RefObject<SVGSVGElement | null>, plan: string): void => {
  const sweeps = useMemo(() => readPlan(plan), [plan])
  useMorph<readonly Sweep[]>(sweeps, {
    origin: sweepOrigin,
    mix: mixSweeps,
    paint: (now) => {
      const drawn = ring.current?.querySelectorAll('path.donut-arc')
      now.forEach((s, i) => drawn?.[i]?.setAttribute('d', drawnArc(s)))
    },
  })
}

/** A share-of-total ring with its legend: segments from data, the tail past six folded into "Other", a focusable legend row and tooltip per segment, a link per segment that has one, and a visually hidden table of the same numbers. */
export const Donut = ({
  data,
  label,
  unit = '',
  format = plainCount,
  emptyLabel = 'No data',
  total,
}: DonutProps) => {
  const id = useId()
  const [active, setActive] = useState<Active>(null)
  const layout = layoutShares(data)
  const hot = layout.slices.find((s) => s.key === active)
  const alone = layout.slices.length === 1
  const ring = useRef<SVGSVGElement>(null)
  useSweep(ring, planOf(layout.slices))
  const figure = useChartSource(() => ({
    label,
    columns: [
      { label: 'Segment', kind: 'text' },
      { label: 'Value', kind: 'count', say: format },
      { label: 'Share', kind: 'percent' },
    ],
    rows: layout.slices.map((s) => [s.label, s.value, s.tenths / 10]),
  }))
  const summary = summaryOf(label, layout, (v) => `${format(v)}${unit ? ` ${unit}` : ''}`)
  return (
    <div ref={figure} className="donut" data-empty={layout.total === 0 ? '' : undefined}>
      <div className="donut-plot">
        <svg
          ref={ring}
          className="donut-svg"
          viewBox="0 0 100 100"
          role="img"
          aria-label={summary}
          aria-describedby={`${id}-t`}
        >
          <circle className="donut-track" cx={C} cy={C} r={R} />
          {layout.slices.map((s) => (
            <Arc key={s.key} slice={s} alone={alone} active={active} onActive={setActive} />
          ))}
        </svg>
        <span className="donut-center" aria-hidden>
          <span className="donut-big mono">
            {hot ? format(hot.value) : layout.total === 0 ? '0' : (total ?? format(layout.total))}
          </span>
          <span className="donut-cap">{hot ? `${hot.label} · ${shareText(hot.tenths)}` : unit}</span>
        </span>
      </div>
      {layout.total === 0 ? (
        <p className="donut-empty">{emptyLabel}</p>
      ) : (
        <ul className="donut-legend" aria-label={`${label} legend`}>
          {layout.slices.map((s) => (
            <LegendRow key={s.key} slice={s} format={format} active={active} onActive={setActive} />
          ))}
        </ul>
      )}
      <table id={`${id}-t`} className="visually-hidden">
        <caption>{label}</caption>
        <thead>
          <tr>
            <th scope="col">Segment</th>
            <th scope="col">Value</th>
            <th scope="col">Share</th>
          </tr>
        </thead>
        <tbody>
          {layout.slices.map((s) => (
            <tr key={s.key}>
              <th scope="row">{s.label}</th>
              <td>{format(s.value)}</td>
              <td>{shareText(s.tenths)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** The reserved box of a donut while its data loads, the same size as the ring so nothing shifts. */
export const DonutSkeleton = () => (
  <div className="donut donut-skeleton" role="status" aria-busy="true" ref={placeholder}>
    <span className="visually-hidden">Loading</span>
    <span className="donut-ring" />
    <span className="donut-lines">
      <span className="skeleton-line" />
      <span className="skeleton-line" />
      <span className="skeleton-line" />
    </span>
  </div>
)
