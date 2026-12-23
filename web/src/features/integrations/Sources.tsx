import { useMemo, useState } from 'react'
import { relative } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Badge, KeyValueList, SearchField } from '../../ui'
import type { RunSource, SourceState } from './read'
import { NoFollowedRepos } from '../onboarding/empty'
import '../bounded.css'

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
  const now = useNow(RELATIVE_TICK_MS)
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

const stateOrder: SourceState[] = ['active', 'webhook', 'idle', 'no-actions']

const matches = (r: RunSource, q: string): boolean =>
  r.repo.toLowerCase().includes(q) || stateLabel[r.state].toLowerCase().includes(q)

/** The summary of every repository (count per state, billed calls per hour) over a searchable list that scrolls inside its own bounded area. */
export const RunSourcesPanel = ({ sources }: { sources: RunSource[] }) => {
  const [query, setQuery] = useState('')
  const counts = useMemo(
    () => stateOrder.map((state) => ({ state, count: sources.filter((r) => r.state === state).length })),
    [sources],
  )
  const billed = useMemo(() => sources.reduce((sum, r) => sum + r.billedPerHour, 0), [sources])
  const q = query.trim().toLowerCase()
  const shown = useMemo(() => (q ? sources.filter((r) => matches(r, q)) : sources), [sources, q])
  if (sources.length === 0) return <NoFollowedRepos />
  return (
    <div className="st-sources">
      <div className="st-sources-head">
        <ul className="st-sources-summary" aria-label="Repositories per state">
          {counts.map(({ state, count }) => (
            <li key={state}>
              <Badge tone={stateTone[state]}>
                {count} {stateLabel[state].toLowerCase()}
              </Badge>
            </li>
          ))}
          <li className="muted">{billed} billed calls/h</li>
        </ul>
        <SearchField
          label="Filter repositories"
          placeholder="Filter repositories"
          value={query}
          onChange={setQuery}
        />
      </div>
      {shown.length === 0 ? (
        <p className="st-hint">No repository matches “{query.trim()}”.</p>
      ) : (
        <div
          className="st-sources-scroll bound-list"
          role="region"
          aria-label="Run data source per repository"
          tabIndex={0}
        >
          <RunSources sources={shown} />
        </div>
      )}
    </div>
  )
}
