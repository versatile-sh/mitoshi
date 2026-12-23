import { plural, relative } from '../../lib/format'
import type { RunSource } from './read'
import type { HookResult, RepoHook } from './webhooks'

/** How this server learns what happens in one repository. */
export type RepoReading = {
  repo: string
  how: string
  tone?: 'warn' | 'danger'
  /** The requests of the GitHub limit it used in the last hour. */
  requests: number
  /** Where the other questions of that hour went, for a person who looks closer. */
  detail: string
  hook?: RepoHook
}

const every = (s: number): string =>
  s >= 90 ? `every ${plural(Math.round(s / 60), 'minute')}` : `every ${plural(Math.round(s), 'second')}`

const EVENT_NAMES: Record<string, string> = {
  workflow_run: 'runs',
  workflow_job: 'jobs',
  check_run: 'checks',
  pull_request: 'pull requests',
  pull_request_review: 'reviews',
  push: 'pushes',
  member: 'changes of its members',
  repository: 'changes of its name or access',
  membership: 'changes of teams',
}

const either = new Intl.ListFormat('en', { style: 'long', type: 'disjunction' })

const eventsNamed = (events: readonly string[]): string =>
  either.format(events.map((e) => EVENT_NAMES[e] ?? e))

type How = Pick<RepoReading, 'how' | 'tone'>

const howSent = (ago: string, missing: readonly string[]): string => {
  const last = ago ? `, the last one ${ago}` : ''
  const but = missing.length > 0 ? `, but no ${eventsNamed(missing)}` : ''
  return `GitHub sends its events${last}${but}.`
}

const howRead = (r: RunSource, hook: RepoHook | undefined, now: number, onDemand: boolean): How => {
  const last = hook?.lastDelivery ?? r.lastDelivery
  const ago = last ? relative(last, now) : ''
  if (hook?.status === 'misconfigured')
    return { tone: 'danger', how: 'GitHub signs its events with another secret, so they are refused.' }
  if (hook?.status === 'stale')
    return { tone: 'warn', how: `The last event came ${ago || 'long ago'}, so GitHub is asked again.` }
  if (r.rateLimitLow)
    return { tone: 'warn', how: 'Waits, because few GitHub requests are left in this hour.' }
  if (r.state === 'no-actions') return { how: 'Has no workflow, so there is nothing to read.' }
  if (r.source === 'webhook') return { how: howSent(ago, hook?.missingEvents ?? []) }
  if (r.pollIntervalS) return { how: `GitHub is asked ${every(r.pollIntervalS)}.` }
  return {
    how: onDemand ? 'Read when you open a page or refresh.' : 'Nothing happens there. A push wakes it.',
  }
}

const detailOf = (r: RunSource): string =>
  [
    r.conditionalPerHour > 0
      ? `${plural(r.conditionalPerHour, 'more question')} had no news and used none.`
      : '',
    r.cacheHitsPerHour > 0 ? `${plural(r.cacheHitsPerHour, 'answer')} came from the store.` : '',
  ]
    .filter(Boolean)
    .join(' ')

const rank = (r: RepoReading): number => {
  if (r.tone) return r.tone === 'danger' ? 0 : 1
  return (r.hook?.missingEvents.length ?? 0) > 0 ? 2 : 3
}

/** Every repository with the way it is read, the ones with a trouble first and then by name. */
export const readings = (
  sources: readonly RunSource[],
  hooks: readonly RepoHook[],
  { now, onDemand }: { now: number; onDemand: boolean },
): RepoReading[] => {
  const byRepo = new Map(hooks.map((h) => [h.repo, h]))
  return sources
    .map((r): RepoReading => {
      const hook = byRepo.get(r.repo)
      return {
        repo: r.repo,
        requests: r.billedPerHour,
        detail: detailOf(r),
        ...howRead(r, hook, now, onDemand),
        ...(hook ? { hook } : {}),
      }
    })
    .toSorted((a, b) => rank(a) - rank(b) || a.repo.localeCompare(b.repo))
}

/** True when GitHub sends every event to this server and the last one was taken. */
export const hookIsFine = (r: HookResult): boolean =>
  r.found && r.active && r.missingEvents.length === 0 && r.lastStatusCode < 400

/** What GitHub said when the events of a repository were set up or checked; `arrives` when this server gets some of it already. */
export const hookAnswer = (r: HookResult, arrives: boolean): string => {
  if (!r.found)
    return arrives
      ? 'It has no webhook of its own. The GitHub App or the organization sends its events.'
      : 'GitHub sends nothing to this server yet.'
  return [
    r.action === 'created' ? 'Set up.' : r.action === 'updated' ? 'Repaired.' : 'It is set up.',
    r.active ? '' : 'It is switched off at GitHub.',
    r.missingEvents.length > 0 ? `GitHub sends no ${eventsNamed(r.missingEvents)}.` : '',
    r.lastStatusCode > 0 ? `This server answered the last event with ${r.lastStatusCode}.` : '',
    r.pingSent ? 'A test event is on its way.' : '',
  ]
    .filter(Boolean)
    .join(' ')
}
