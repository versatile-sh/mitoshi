import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge } from '../../ui'
import { KeyValueList } from '../settings/KeyValue'
import type { RunSource } from './read'
import { NoFollowedRepos } from '../onboarding/empty'

const every = (s: number | null): string => {
  if (s === null) return '—'
  if (s <= 0) return 'not polling yet'
  return s >= 90 ? `every ${Math.round(s / 60)} min` : `every ${Math.round(s)} s`
}

/** The hint of one repository: when GitHub last pushed, how often it is polled and what that costs. */
export const sourceHint = (r: RunSource, now: number): string => {
  const pushed = r.lastDelivery ? `last delivery ${relative(r.lastDelivery, now)}` : 'no delivery seen'
  const free = r.conditionalPerHour > 0 ? `, ${r.conditionalPerHour} free conditional/h` : ''
  const hits = r.cacheHitsPerHour > 0 ? `, ${r.cacheHitsPerHour} from the store/h` : ''
  const pause = r.rateLimitLow ? ', paused near the rate limit' : ''
  return `${pushed}, ${r.source === 'webhook' ? 'safety poll' : 'poll'} ${every(r.pollIntervalS)}, ${r.billedPerHour} billed calls/h${free}${hits}${pause}`
}

/** Per repository: webhook or polling, with the numbers that show how much GitHub is asked. */
export const RunSources = ({ sources }: { sources: RunSource[] }) => {
  const now = useNow()
  if (sources.length === 0) return <NoFollowedRepos />
  return (
    <KeyValueList
      items={sources.map((r) => ({
        key: r.repo,
        value: (
          <Badge tone={r.source === 'webhook' ? 'ok' : 'neutral'}>
            {r.source === 'webhook' ? 'Webhook' : 'Polling'}
          </Badge>
        ),
        hint: sourceHint(r, now),
      }))}
    />
  )
}
