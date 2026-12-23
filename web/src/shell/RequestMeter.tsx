import type { ReactNode } from 'react'
import { useConfig } from '../app/config'
import {
  budgetLevel,
  NO_LIMIT,
  spentElsewhere,
  useRequestBudget,
  type RequestBudget,
} from '../features/fleet/requestBudget'
import { hhmm, until } from '../lib/format'
import { useNow } from '../lib/now'
import { localeOf, setPref, usePrefs } from '../lib/prefs'
import { Button, Icon, Popover } from '../ui'

const RING = 2 * Math.PI * 16
const MINUTE_MS = 60_000

const Ring = ({ part, children }: { part?: number; children: ReactNode }) => (
  <>
    <svg viewBox="0 0 36 36" aria-hidden>
      <circle cx="18" cy="18" r="16" />
      {part === undefined ? null : (
        <circle cx="18" cy="18" r="16" strokeDasharray={`${part * RING} ${RING}`} />
      )}
    </svg>
    <span className="req-pct">{children}</span>
  </>
)

const Fact = ({ name, value }: { name: string; value: string }) => (
  <div>
    <dt>{name}</dt>
    <dd className="mono">{value}</dd>
  </div>
)

type DetailsProps = { budget: RequestBudget; now: number; count: (n: number) => string }

const renewal = ({ resetAt }: RequestBudget, now: number): string =>
  Date.parse(resetAt) > now ? `${hhmm(new Date(resetAt))} · ${until(resetAt, now)}` : hhmm(new Date(resetAt))

const Details = ({ budget, now, count }: DetailsProps) => (
  <>
    <p className="req-about">
      GitHub accepts {count(budget.limit)} requests an hour from your login. Every program that uses the same
      login shares them.
    </p>
    <dl className="req-facts">
      <Fact name="Left" value={`${count(budget.remaining)} of ${count(budget.limit)}`} />
      <Fact name="Renews" value={renewal(budget, now)} />
      <Fact name="Used by Mitoshi" value={count(budget.share.spent)} />
      <Fact name="Used by other programs" value={count(spentElsewhere(budget))} />
      <Fact name="Limit for Mitoshi" value={count(budget.share.limit)} />
    </dl>
  </>
)

type Shown = { said: string; sub: string; ring: ReactNode; details: ReactNode }

const unlimited: Shown = {
  said: 'GitHub requests: no limit',
  sub: 'No limit',
  ring: (
    <span className="req-ring">
      <Ring>
        <Icon name="infinity" size={18} />
      </Ring>
    </span>
  ),
  details: (
    <p className="req-about">
      Your GitHub sets no limit of requests. When its administrator sets one, you see here what is left of it.
    </p>
  ),
}

const limited = (budget: RequestBudget, now: number, count: (n: number) => string): Shown => {
  const part = budget.remaining / budget.limit
  return {
    said: `GitHub requests: ${count(budget.remaining)} of ${count(budget.limit)} left`,
    sub: `${count(budget.remaining)} left · renews ${hhmm(new Date(budget.resetAt))}`,
    ring: (
      <span className={`req-ring is-${budgetLevel(budget)}`}>
        <Ring part={part}>{Math.floor(100 * part)}%</Ring>
      </span>
    ),
    details: <Details budget={budget} now={now} count={count} />,
  }
}

/** What is left of the requests GitHub accepts in an hour, at the foot of the menu; the place is kept while the first answer is on its way. */
export const RequestMeter = ({ expanded }: { expanded: boolean }) => {
  const { mode } = useConfig()
  const prefs = usePrefs()
  const now = useNow(MINUTE_MS)
  const off = mode === 'server' || prefs.requests === 'hidden'
  const { data, isLoading } = useRequestBudget(off)
  if (off || (!isLoading && !data)) return null
  if (!data) return <div className="req is-waiting" />
  const { said, sub, ring, details } =
    data === NO_LIMIT ? unlimited : limited(data, now, (n) => n.toLocaleString(localeOf(prefs)))
  return (
    <Popover
      label={said}
      title="GitHub requests"
      placement={expanded ? 'top-start' : 'right-end'}
      caret={false}
      triggerClassName="req"
      {...(expanded ? {} : { tip: said })}
      trigger={
        <>
          {ring}
          <span className="req-text">
            <span className="req-name">GitHub requests</span>
            <span className="req-sub">{sub}</span>
          </span>
        </>
      }
    >
      {(close) => (
        <div className="req-panel">
          {details}
          <Button
            onClick={() => {
              close()
              setPref('requests', 'hidden')
            }}
          >
            Hide from the menu
          </Button>
        </div>
      )}
    </Popover>
  )
}
