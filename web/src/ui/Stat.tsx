import { useRef, type ReactNode } from 'react'
import { panelParam } from '../lib/panelLink'
import { Icon } from './Icon'
import { PanelHead, type SeeAll } from './PanelHead'
import { RouteLink } from './RouteLink'
import { RunPanelMenu, type PanelTools } from './RunPanelMenu'
import { Trendline } from './Trendline'

export type StatTone = 'neutral' | 'ok' | 'warn' | 'danger'

export type StatDelta = { text: string; tone: StatTone; dir?: 'up' | 'down' }

export type StatProps = {
  id: string
  title: string
  info: ReactNode
  value?: string
  tone?: StatTone
  sub?: ReactNode
  delta?: StatDelta
  spark?: { values: (number | null)[]; mark?: number; label: string; kind?: 'line' | 'bars' }
  gauge?: number
  off?: string
  menu?: PanelTools
  stale?: boolean
  drill?: SeeAll
}

const UNIT = /(\d[\d.,]*)|([^\d]+)/g

const Figure = ({ text }: { text: string }) => (
  <>
    {Array.from(text.matchAll(UNIT), (m, i) =>
      m[1] ? (
        <span key={i}>{m[1]}</span>
      ) : (
        <span key={i} className="stat-unit">
          {m[2]}
        </span>
      ),
    )}
  </>
)

export const Stat = ({
  id,
  title,
  info,
  value,
  tone = 'neutral',
  sub,
  delta,
  spark,
  gauge,
  off,
  menu,
  stale,
  drill,
}: StatProps) => {
  const ref = useRef<HTMLElement>(null)
  const linked = panelParam() === id
  return (
    <section
      ref={ref}
      id={id}
      className={`stat tone-${tone}${off ? ' is-off' : ''}${linked ? ' is-linked' : ''}`}
      aria-labelledby={`${id}-title`}
    >
      <PanelHead
        id={id}
        title={title}
        info={info}
        variant="stat"
        menu={menu && !off ? <RunPanelMenu id={id} title={title} target={ref} tools={menu} /> : undefined}
        stale={stale ?? false}
      />
      {off ? (
        <p className="stat-off">{off}</p>
      ) : (
        <>
          <p className="stat-value mono">
            {drill ? (
              <RouteLink
                to={drill.to}
                className="row-link"
                aria-label={`${drill.label}: ${title} ${value ?? ''}`.trim()}
              >
                <Figure text={value ?? '–'} />
              </RouteLink>
            ) : (
              <span>
                <Figure text={value ?? '–'} />
              </span>
            )}
            {delta ? (
              <span className={`stat-delta tone-${delta.tone}`}>
                {delta.dir ? <Icon name={delta.dir === 'up' ? 'arrow-up' : 'arrow-down'} size={12} /> : null}
                {delta.text}
              </span>
            ) : null}
          </p>
          {sub ? (
            <p className="stat-sub" {...(typeof sub === 'string' ? { title: sub } : {})}>
              {sub}
            </p>
          ) : null}
          {spark ? (
            <Trendline
              values={spark.values}
              label={spark.label}
              tone={tone}
              {...(spark.kind ? { kind: spark.kind } : {})}
              {...(spark.mark !== undefined ? { mark: spark.mark } : {})}
            />
          ) : gauge !== undefined ? (
            <span className={`stat-gauge tone-${tone}`} aria-hidden>
              <span style={{ ['--fill' as string]: Math.max(0, Math.min(100, gauge)) / 100 }} />
            </span>
          ) : null}
        </>
      )}
    </section>
  )
}
