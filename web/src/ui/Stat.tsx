import { useRef, type ReactNode } from 'react'
import { panelParam } from '../lib/panelLink'
import { Figure } from './Figure'
import { Icon } from './Icon'
import { PanelHead, type SeeAll } from './PanelHead'
import { isLeftOut, usePanelPlace } from './PanelPlace'
import { RollupBar, type RollupSegment } from './RollupBar'
import { RouteLink } from './RouteLink'
import { RunPanelMenu, type PanelTools } from './RunPanelMenu'
import { hasTrend, Trendline } from './Trendline'

export type StatTone = 'neutral' | 'ok' | 'warn' | 'danger'

/** How far a figure moved. A tile with no room for the `unit` leaves it to a screen reader. */
export type StatDelta = { text: string; unit?: string; tone: StatTone; dir?: 'up' | 'down' }

export type StatProps = {
  id: string
  title: string
  info: ReactNode
  value?: string
  /** A state in two or three words, in the place of a figure. */
  words?: string
  tone?: StatTone
  /** The line under the figure; an empty one keeps its room until there is something to say. */
  sub?: ReactNode
  delta?: StatDelta
  spark?: { values: (number | null)[]; mark?: number; label: string; kind?: 'line' | 'bars'; color?: string }
  gauge?: number
  /** How the whole divides, as a bar at the foot. */
  parts?: { segments: RollupSegment[]; label: string }
  off?: string
  menu?: PanelTools
  stale?: boolean
  drill?: SeeAll
}

/** One figure with its title, what it means, an optional small chart and an optional link. A card with a `spark` keeps the room of the chart while nothing was measured, and one without a figure yet the room of its `sub`, so a row of cards has one shape from the first paint. */
export const Stat = ({
  id: own,
  title: named,
  info,
  value,
  words,
  tone = 'neutral',
  sub,
  delta,
  spark,
  gauge,
  parts,
  off,
  menu,
  stale,
  drill,
}: StatProps) => {
  const ref = useRef<HTMLElement>(null)
  const place = usePanelPlace()
  const id = place?.id ?? own
  const title = place?.title ?? named
  const isBare = place?.bare === true
  const linked = panelParam() === id
  const tools = place ? (menu ?? {}) : off ? undefined : menu
  const shown = words ?? value ?? '–'
  const figure = words === undefined ? <Figure text={shown} /> : words
  const waits = value === undefined && words === undefined
  if (isLeftOut(place, own)) return null
  return (
    <section
      ref={ref}
      id={id}
      className={`stat tone-${tone}${off ? ' is-off' : ''}${linked ? ' is-linked' : ''}`}
      aria-labelledby={isBare ? undefined : `${id}-title`}
    >
      {isBare ? null : (
        <PanelHead
          id={id}
          title={title}
          about={place?.about}
          leavesOut={place?.leavesOut}
          info={info}
          variant="stat"
          menu={tools ? <RunPanelMenu id={id} title={title} target={ref} tools={tools} /> : undefined}
          stale={stale ?? false}
        />
      )}
      {off ? (
        <p className="stat-off">{off}</p>
      ) : (
        <>
          <p className={words === undefined ? 'stat-value mono' : 'stat-value is-words'}>
            {drill ? (
              <RouteLink
                to={drill.to}
                className="row-link"
                aria-label={`${drill.label}: ${title} ${words ?? value ?? ''}`.trim()}
              >
                {figure}
              </RouteLink>
            ) : (
              <span>{figure}</span>
            )}
            {delta ? (
              <span className={`stat-delta tone-${delta.tone}`}>
                {delta.dir ? <Icon name={delta.dir === 'up' ? 'arrow-up' : 'arrow-down'} size={12} /> : null}
                <span>
                  {delta.text}
                  {delta.unit ? <span className="stat-delta-unit"> {delta.unit}</span> : null}
                </span>
              </span>
            ) : null}
          </p>
          {sub || sub === '' || waits ? (
            <p
              key={words !== undefined || /\d/.test(shown) ? 'figure' : 'none'}
              className="stat-sub"
              {...(sub && typeof sub === 'string' ? { title: sub } : {})}
            >
              {sub || '\u00a0'}
            </p>
          ) : null}
          {spark && !hasTrend(spark.values) ? (
            <span className="spark is-quiet" aria-hidden />
          ) : spark ? (
            <Trendline
              values={spark.values}
              label={spark.label}
              tone={tone}
              color={spark.color}
              {...(spark.kind ? { kind: spark.kind } : {})}
              {...(spark.mark !== undefined ? { mark: spark.mark } : {})}
            />
          ) : gauge !== undefined ? (
            <span className={`stat-gauge tone-${tone}`} aria-hidden>
              <span style={{ ['--fill' as string]: Math.max(0, Math.min(100, gauge)) / 100 }} />
            </span>
          ) : parts ? (
            <RollupBar segments={parts.segments} label={parts.label} />
          ) : null}
        </>
      )}
    </section>
  )
}
