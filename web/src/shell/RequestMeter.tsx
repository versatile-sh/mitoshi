import { useConfig } from '../app/config'
import {
  budgetLevel,
  spentElsewhere,
  useRequestBudget,
  type BudgetLevel,
  type RequestBudget,
} from '../features/fleet/requestBudget'
import { hhmm, until } from '../lib/format'
import { useNow } from '../lib/now'
import { localeOf, setPref, usePrefs } from '../lib/prefs'
import { Button, Popover } from '../ui'

const RING = 2 * Math.PI * 16
const MINUTE_MS = 60_000

const Ring = ({ part, level }: { part: number; level: BudgetLevel }) => (
  <span className={`req-ring is-${level}`}>
    <svg viewBox="0 0 36 36" aria-hidden>
      <circle cx="18" cy="18" r="16" />
      <circle cx="18" cy="18" r="16" strokeDasharray={`${part * RING} ${RING}`} />
    </svg>
    <span className="req-pct">{Math.floor(100 * part)}%</span>
  </span>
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

/** What is left of the requests GitHub accepts in an hour, at the foot of the menu; the place is kept while the first answer is on its way. */
export const RequestMeter = ({ expanded }: { expanded: boolean }) => {
  const { mode } = useConfig()
  const prefs = usePrefs()
  const now = useNow(MINUTE_MS)
  const off = mode === 'server' || prefs.requests === 'hidden'
  const { data, isLoading } = useRequestBudget(off)
  if (off || (!isLoading && !data)) return null
  if (!data) return <div className="req is-waiting" />
  const level = budgetLevel(data)
  const count = (n: number): string => n.toLocaleString(localeOf(prefs))
  const part = data.remaining / data.limit
  const said = `GitHub requests: ${count(data.remaining)} of ${count(data.limit)} left`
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
          <Ring part={part} level={level} />
          <span className="req-text">
            <span className="req-name">GitHub requests</span>
            <span className="req-sub">
              {count(data.remaining)} left · renews {hhmm(new Date(data.resetAt))}
            </span>
          </span>
        </>
      }
    >
      {(close) => (
        <div className="req-panel">
          <Details budget={data} now={now} count={count} />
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
