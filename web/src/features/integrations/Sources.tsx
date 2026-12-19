import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, KeyValueList } from '../../ui'
import type { RunSource, SourceState } from './read'
import { NoFollowedRepos } from '../onboarding/empty'

const every = (s: number | null): string => {
  if (s === null) return '—'
  if (s <= 0) return 'not polling yet'
  return s >= 90 ? `every ${Math.round(s / 60)} min` : `every ${Math.round(s)} s`
}

const stateLabel: Record<SourceState, string> = {
  active: 'Active',
  webhook: 'Webhook',
  idle: 'Idle',
  'no-actions': 'No Actions',
}

const stateTone = { active: 'info', webhook: 'ok', idle: 'neutral', 'no-actions': 'neutral' } as const

const cadence = (r: RunSource): string => {
  switch (r.state) {
    case 'no-actions':
      return 'no workflows, nothing to poll'
    case 'idle':
      return 'wakes on push'
    case 'webhook':
      return `safety poll ${every(r.pollIntervalS)}`
    default:
      return `poll ${every(r.pollIntervalS)}`
  }
}

/** The hint of one repository: when GitHub last pushed, how often it is polled and what that costs. */
export const sourceHint = (r: RunSource, now: number): string => {
  const pushed = r.lastDelivery ? `last delivery ${relative(r.lastDelivery, now)}` : 'no delivery seen'
  const free = r.conditionalPerHour > 0 ? `, ${r.conditionalPerHour} free conditional/h` : ''
  const hits = r.cacheHitsPerHour > 0 ? `, ${r.cacheHitsPerHour} from the store/h` : ''
  const pause = r.rateLimitLow ? ', paused near the rate limit' : ''
  return `${pushed}, ${cadence(r)}, ${r.billedPerHour} billed calls/h${free}${hits}${pause}`
}

/** Per repository: no Actions, idle, active or webhook, with the numbers that show how much GitHub is asked. */
export const RunSources = ({ sources }: { sources: RunSource[] }) => {
  const now = useNow()
  if (sources.length === 0) return <NoFollowedRepos />
  return (
    <KeyValueList
      items={sources.map((r) => ({
        key: r.repo,
        code: true,
        value: <Badge tone={stateTone[r.state]}>{stateLabel[r.state]}</Badge>,
        hint: sourceHint(r, now),
      }))}
    />
  )
}
