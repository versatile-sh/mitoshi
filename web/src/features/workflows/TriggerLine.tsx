import { dateTime } from '../../lib/format'
import { Badge } from '../../ui'
import { nextOf } from './cron'
import type { Triggers } from './triggers'

const eventLabel: Record<string, string> = { workflow_dispatch: 'manual' }

/** The next scheduled firing of a workflow in the chosen time zone, or null without a valid schedule. */
export const nextRunText = (triggers: Triggers, now: number): string | null => {
  const at = nextOf(triggers.crons, new Date(now))
  return at ? dateTime(at.getTime()) : null
}

/** What starts a workflow, in one line: its events, its schedules and when the next one is due. */
export const TriggerLine = ({ triggers, now }: { triggers: Triggers; now: number }) => {
  const next = nextRunText(triggers, now)
  const events = [...triggers.events, ...triggers.others]
  return (
    <p className="wf-starts">
      <span className="muted">Starts on</span>
      {events.map((e) => (
        <Badge key={e} tone="neutral">
          {eventLabel[e] ?? e.replaceAll('_', ' ')}
        </Badge>
      ))}
      {triggers.crons.map((c) => (
        <code key={c} className="mono">
          {c}
        </code>
      ))}
      {triggers.crons.length > 0 ? (
        <span className="muted">{next ? `next ${next}` : 'no next run'}</span>
      ) : null}
    </p>
  )
}
