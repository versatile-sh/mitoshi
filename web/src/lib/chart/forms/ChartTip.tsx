import type { CSSProperties, ReactNode } from 'react'
import type { Plot } from '../chartKit'

export type Swatch = 'line' | 'bar' | 'band' | 'dot' | 'before'

export type TipRow = { key: string; label: string; value: string; color?: string; swatch?: Swatch }

export type ChartTipProps = {
  x: number
  y?: number
  plot: Plot
  title: string
  rows: TipRow[]
  note?: ReactNode
}

const GAP = 12
const MAX = 272

/** The mark of a series beside its name: a stroke for a line, a block for a bar, a wash for a band, a disc for a point, dots for an earlier period. */
export const Swatch = ({ color, as = 'line' }: { color: string; as?: Swatch }) => {
  const style = { ['--c' as string]: color }
  return as === 'before' ? (
    <svg className="ch-swatch is-before" viewBox="0 0 14 2" style={style} aria-hidden>
      <path className="ch-before" d="M1,1H14" />
    </svg>
  ) : (
    <i className={`ch-swatch is-${as}`} style={style} aria-hidden />
  )
}

/** The one tooltip of every chart: the value first, its series after it, beside the mark and never outside the plot. */
export const ChartTip = ({ x, y, plot, title, rows, note }: ChartTipProps) => {
  const left = x > plot.w / 2
  const above = y !== undefined && y > plot.h / 2
  const room = Math.min(MAX, Math.max(0, left ? x : plot.w - x) - GAP)
  const style: CSSProperties & Record<`--${string}`, string> = {
    '--x': `${left ? x - GAP : x + GAP}px`,
    '--y': `${y === undefined ? 0 : above ? y - GAP / 2 : y + GAP / 2}px`,
    maxInlineSize: `${room}px`,
  }
  return (
    <div className={`ch-tip${left ? ' is-left' : ''}${above ? ' is-above' : ''}`} style={style}>
      <p className="ch-tip-title">{title}</p>
      {rows.length > 0 ? (
        <ul className="ch-tip-rows">
          {rows.map((r) => (
            <li key={r.key}>
              {r.color ? <Swatch color={r.color} {...(r.swatch ? { as: r.swatch } : {})} /> : null}
              <strong className="mono">{r.value}</strong>
              <span>{r.label}</span>
            </li>
          ))}
        </ul>
      ) : null}
      {note ? <p className="ch-tip-note">{note}</p> : null}
    </div>
  )
}
