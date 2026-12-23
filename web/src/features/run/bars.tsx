import { tickLabel } from '../../lib/chart/tickLabel'
import { tickStep } from './chart'
import './bars.css'

const TICKS = 4

/** The part of an axis of `span` seconds that a time takes, as a length for CSS. */
export const share = (seconds: number, span: number): string => `${span > 0 ? (seconds / span) * 100 : 0}%`

/** The style of the box around bars on one axis of `span` seconds: how far apart its hairlines stand. */
export const ticksOf = (span: number) => ({ ['--bar-tick' as string]: share(tickStep(span, TICKS), span) })

/** The times over bars that share one axis from 0 to `span` seconds. */
export const BarAxis = ({ span }: { span: number }) => {
  const step = tickStep(span, TICKS)
  return (
    <span className="bar-axis mono">
      {Array.from({ length: Math.floor(span / step) + 1 }, (_, i) => i * step).map((t) => (
        <span key={t} style={{ insetInlineStart: share(t, span) }}>
          {t === 0 ? '0' : tickLabel(t)}
        </span>
      ))}
    </span>
  )
}
