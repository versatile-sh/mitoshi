import { dateTime } from '../../lib/format'
import { Badge } from '../../ui'
import { nextOf } from './cron'
import type { Triggers } from './triggers'

const eventLabel: Record<string, string> = {
  push: 'push',
  pull_request: 'pull_request',
  schedule: 'schedule',
  workflow_dispatch: 'manual',
}

/** The next scheduled firing of a workflow in the chosen time zone, or null without a valid schedule. */
export const nextRunText = (triggers: Triggers, now: number): string | null => {
  const at = nextOf(triggers.crons, new Date(now))
  return at ? dateTime(at.getTime()) : null
}

/** What starts a workflow: one chip per event, then each cron with its next run in local time. */
export const TriggerChips = ({ triggers, now, detail = false }: { triggers: Triggers; now: number; detail?: boolean }) => {
  const next = nextRunText(triggers, now)
  return (
    <div className="wf-triggers">
      <span className="wf-chips">
        {triggers.events.map((e) => (
          <Badge key={e} tone={e === 'schedule' ? 'accent' : 'neutral'}>
            {eventLabel[e] ?? e}
          </Badge>
        ))}
        {detail
          ? triggers.others.map((o) => (
              <Badge key={o} tone="neutral">
                {o}
              </Badge>
            ))
          : null}
      </span>
      {triggers.crons.length > 0 ? (
        <span className="wf-cron">
          {detail ? (
            triggers.crons.map((c) => (
              <code key={c} className="mono">
                {c}
              </code>
            ))
          ) : (
            <code className="mono">{triggers.crons[0]}</code>
          )}
          {next ? <span className="muted">next {next}</span> : <span className="muted">no next run</span>}
        </span>
      ) : null}
    </div>
  )
}
