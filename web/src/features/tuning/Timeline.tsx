import { useMemo } from 'react'
import { duration, plural } from '../../lib/format'
import { axisLabel } from '../../lib/chart/chartKit'
import { axisTicks, lanesOf, type Lane, type Plan, type Span } from './whatif'

const place = (from: number, to: number, max: number) => ({
  ['--x' as string]: Math.max(0, from) / max,
  ['--w' as string]: Math.max(0, to - from) / max,
})

const Bars = ({ span, max, look }: { span: Span; max: number; look: 'now' | 'next' }) => (
  <>
    <span className={`wi-bar is-wait is-${look}`} style={place(span.readyS, span.startS, max)} />
    <span
      className={`wi-bar is-${look}${span.critical ? ' is-critical' : ''}`}
      style={place(span.startS, span.endS, max)}
    />
  </>
)

const say = (s: Span | null): string =>
  s ? `${plural(s.machines, 'machine')}, from ${duration(s.startS)} to ${duration(s.endS)}` : 'does not run'

const spoken = (l: Lane, changed: boolean): string =>
  changed ? `${l.id}. Today ${say(l.now)}. With the changes ${say(l.next)}` : `${l.id}. ${say(l.now)}`

/** When each job of a run works, today and with the changes, on one axis; a row chooses the job to change. */
export const Timeline = ({
  today,
  after,
  chosen,
  onChoose,
}: {
  today: Plan
  after: Plan | null
  chosen: string | null
  onChoose: (job: string) => void
}) => {
  const lanes = useMemo(() => lanesOf(today, after ?? today), [today, after])
  const max = Math.max(today.wallS, after?.wallS ?? 0, 1)
  const ticks = axisTicks(max)
  const known = new Set(today.legs.map((l) => l.job))
  return (
    <div className="wi-time-map">
      <ul className="wi-legend">
        {after ? <li className="is-now">Today</li> : null}
        <li className="is-next">{after ? 'With the changes' : 'Working'}</li>
        <li className="is-critical">On the critical path</li>
        <li className="is-wait">Waiting for a runner</li>
      </ul>
      <div className="wi-axis" aria-hidden>
        <span />
        <span className="wi-scale">
          {ticks.map((t) => (
            <span key={t} className="mono" style={{ insetInlineStart: `${(100 * t) / max}%` }}>
              {axisLabel('seconds', t)}
            </span>
          ))}
        </span>
        <span />
      </div>
      <ul className="wi-lanes">
        {lanes.map((l) => {
          const shown = after ? l.next : l.now
          const lane = shown?.critical ? 'wi-lane is-critical' : 'wi-lane'
          const row = (
            <>
              <span className="wi-name clip">{l.id}</span>
              <span className="wi-track">
                {ticks.map((t) => (
                  <span key={t} className="wi-tick" style={{ insetInlineStart: `${(100 * t) / max}%` }} />
                ))}
                {after && l.now ? <Bars span={l.now} max={max} look="now" /> : null}
                {shown ? <Bars span={shown} max={max} look="next" /> : null}
              </span>
              <span className="wi-took mono">{shown ? duration(shown.endS - shown.startS) : 'gone'}</span>
            </>
          )
          return (
            <li key={l.id}>
              {known.has(l.id) ? (
                <button
                  type="button"
                  className={l.id === chosen ? `${lane} is-chosen` : lane}
                  aria-pressed={l.id === chosen}
                  aria-label={spoken(l, after !== null)}
                  onClick={() => onChoose(l.id)}
                >
                  {row}
                </button>
              ) : (
                <span className={lane}>{row}</span>
              )}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
