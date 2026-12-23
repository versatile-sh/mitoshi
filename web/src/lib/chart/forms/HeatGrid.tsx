import { useMemo, useState, type FocusEvent, type KeyboardEvent, type PointerEvent } from 'react'
import { axisLabel } from '../chartKit'
import { useChartSource } from '../source'
import { useElementSize } from '../useElementSize'
import { ChartTip } from './ChartTip'
import { exact, measured } from './exact'
import {
  cellStep,
  HEAT_MAX,
  hottest,
  labelLeft,
  peakOf,
  shade,
  shadeWithin,
  strideOf,
  type Cell,
} from './grid'
import { gridSource } from './sources'
import type { HeatGridProps } from './types'
import { Vacant } from './Vacant'
import { focusedByKeyboard } from '../../keyboardFocus'
import './forms.css'

const STEPS = [0.2, 0.4, 0.6, 0.8, 1]

const Shade = ({ v, children }: { v: number; children: string }) => (
  <span className="ch-scale-steps">
    <i aria-hidden style={{ ['--v' as string]: v }} />
    {children}
  </span>
)

const same = (a: Cell | null, b: Cell): boolean => a?.row === b.row && a.col === b.col

/** A value for every pair of a row and a column as the strength of one hue, for a rhythm such as weekday by hour; hover, tap or the arrow keys read a cell. */
export const HeatGrid = (props: HeatGridProps) => {
  const { label, rows: allRows, cols: allCols, values, kind, bounds, onPick } = props
  const figure = useChartSource(() => gridSource(props))
  const [plot, plotRef] = useElementSize()
  const [at, setAt] = useState<Cell | null>(null)
  const rows = allRows.slice(0, HEAT_MAX.rows)
  const cols = allCols.slice(0, HEAT_MAX.cols)
  const cut = allRows.length - rows.length + (allCols.length - cols.length)
  const peak = useMemo(() => peakOf(values), [values])
  const ready = plot.w > 0 && plot.h > 0 && rows.length > 0 && cols.length > 0
  const w = plot.w / Math.max(1, cols.length)
  const h = plot.h / Math.max(1, rows.length)
  const stride = strideOf(cols, w)
  const painted = (v: number): number => (bounds ? shadeWithin(v, bounds) : shade(v, peak))
  const value = (c: Cell): number | null => values[c.row]?.[c.col] ?? null
  const name = (c: Cell): string => `${rows[c.row] ?? ''}, ${cols[c.col] ?? ''}`
  const told = (c: Cell): string => {
    const v = value(c)
    return measured(v) ? exact(kind, v) : 'No data'
  }

  const read = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    const next = {
      row: Math.min(rows.length - 1, Math.max(0, Math.floor((e.clientY - box.top) / h))),
      col: Math.min(cols.length - 1, Math.max(0, Math.floor((e.clientX - box.left) / w))),
    }
    if (!same(at, next)) setAt(next)
  }
  const pick = (): void => {
    if (at) onPick?.(at.row, at.col)
  }
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === 'Escape') {
      setAt(null)
      return
    }
    if (onPick && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault()
      pick()
      return
    }
    const next = cellStep(e.key, at ?? hottest(values), rows.length, cols.length)
    if (next === null) return
    e.preventDefault()
    setAt(next)
  }

  return (
    <figure className="ch ch-heat" ref={figure}>
      <div className="ch-heat-body">
        <ul className="ch-heat-rows" aria-hidden>
          {rows.map((r, i) => (
            <li key={i}>{r}</li>
          ))}
        </ul>
        <div
          ref={plotRef}
          className={`chart-plot${onPick ? ' is-pickable' : ''}`}
          role="group"
          tabIndex={0}
          aria-label={`${label}. Arrow keys read each cell${onPick ? ', Enter picks it' : ''}.`}
          onPointerMove={read}
          onPointerDown={read}
          onPointerLeave={() => setAt(null)}
          onClick={pick}
          onKeyDown={keys}
          onFocus={(e: FocusEvent<HTMLDivElement>) => {
            if (focusedByKeyboard(e.currentTarget)) setAt(hottest(values))
          }}
          onBlur={() => setAt(null)}
        >
          {ready ? (
            <svg className="chart-svg" width={plot.w} height={plot.h} aria-hidden>
              {rows.map((_, r) =>
                cols.map((__, c) => {
                  const v = value({ row: r, col: c })
                  const box = {
                    x: c * w + 1,
                    y: r * h + 1,
                    width: Math.max(1, w - 2),
                    height: Math.max(1, h - 2),
                  }
                  return (
                    <g key={`${r}/${c}`}>
                      <rect className={measured(v) ? 'ch-heat-zero' : 'ch-heat-none'} {...box} rx={2} />
                      {measured(v) ? (
                        <rect className="ch-heat-cell" {...box} rx={2} style={{ opacity: painted(v) }} />
                      ) : null}
                    </g>
                  )
                }),
              )}
              {at ? (
                <rect
                  className="ch-heat-at"
                  x={at.col * w + 0.5}
                  y={at.row * h + 0.5}
                  width={Math.max(1, w - 1)}
                  height={Math.max(1, h - 1)}
                  rx={2.5}
                />
              ) : null}
            </svg>
          ) : null}
          <Vacant when={ready && !values.some((row) => row.some(measured))}>No data in this range</Vacant>
          {ready && at ? (
            <ChartTip
              x={(at.col + 0.5) * w}
              y={(at.row + (at.row >= rows.length / 2 ? 0 : 1)) * h}
              plot={plot}
              title={name(at)}
              rows={[{ key: 'v', label: '', value: told(at) }]}
            />
          ) : null}
          <span className="visually-hidden" aria-live="polite">
            {at ? `${name(at)}. ${told(at)}` : ''}
          </span>
        </div>
        <div className="chart-x" aria-hidden>
          {ready
            ? cols.map((c, i) =>
                i % stride === 0 ? (
                  <span
                    key={i}
                    className="chart-xtick mono"
                    style={{ insetInlineStart: `${labelLeft(i, c, w, plot.w)}px` }}
                  >
                    {c}
                  </span>
                ) : null,
              )
            : null}
        </div>
      </div>
      <p className="ch-scale">
        {bounds ? (
          <>
            {bounds.map((b) => (
              <Shade key={b} v={shadeWithin(b, bounds)}>{`up to ${axisLabel(kind, b)}`}</Shade>
            ))}
            <Shade v={shadeWithin(Infinity, bounds)}>longer</Shade>
          </>
        ) : (
          <>
            <span className="mono">{axisLabel(kind, 0)}</span>
            <span className="ch-scale-steps" aria-hidden>
              <i style={{ ['--v' as string]: 0 }} />
              {STEPS.map((s) => (
                <i key={s} style={{ ['--v' as string]: shade(s, 1) }} />
              ))}
            </span>
            <span className="mono">{exact(kind, peak)}</span>
          </>
        )}
        {cut > 0 ? <span className="ch-more">{`${cut} more not drawn`}</span> : null}
      </p>
    </figure>
  )
}
