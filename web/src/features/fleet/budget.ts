import { hhmm } from '../../lib/format'
import type { RepoSync } from '../../model/types'

export type Halt = { kind: 'budget' | 'rate_limit'; until: Date }

export const BUDGET_DOC = 'https://github.com/versatile-sh/mitoshi/blob/main/docs/CONFIG.md#github-budget'

/** Why fetching is held, if it is: GitHub's own limit wins over Mitoshi's background share, and the latest resume time wins within a kind. */
export const haltOf = (syncs: readonly RepoSync[] | undefined): Halt | null => {
  let found: Halt | null = null
  for (const s of syncs ?? []) {
    const kind = s.stale === 'rate_limit' ? 'rate_limit' : s.stale === 'budget' ? 'budget' : null
    if (kind === null || s.paused_until === undefined) continue
    const until = new Date(s.paused_until)
    if (Number.isNaN(until.getTime())) continue
    if (found === null || (kind === 'rate_limit' && found.kind === 'budget')) found = { kind, until }
    else if (kind === found.kind && until > found.until) found = { kind, until }
  }
  return found
}

/** The sentence of the app-level notice for a halt. */
export const haltLine = (halt: Halt): string =>
  halt.kind === 'rate_limit'
    ? `GitHub rate limit reached. Mitoshi resumes at ${hhmm(halt.until)}. Stored runs stay visible.`
    : `Background refresh paused: Mitoshi spent its share of your GitHub hourly limit. It resumes at ${hhmm(halt.until)}. Pages you open still load live, and stored runs stay visible.`

/** The one-line freshness note shown above a list while a halt holds. */
export const pausedLine = (halt: Halt): string =>
  halt.kind === 'rate_limit'
    ? `GitHub rate limit reached until ${hhmm(halt.until)}. Showing the stored runs.`
    : `Background refresh paused until ${hhmm(halt.until)}. Showing the stored runs.`

export type EmptyGap = { title: string; why: string }

/** What to say instead of "nothing here" when an empty list may only mean the data was never fetched. */
export const gapOf = (syncs: readonly RepoSync[] | undefined): EmptyGap | null => {
  const halt = haltOf(syncs)
  const never = (syncs ?? []).filter((s) => s.synced_at === null && s.stored === 0)
  if (halt !== null && never.length > 0)
    return {
      title: 'Not fetched yet',
      why:
        halt.kind === 'rate_limit'
          ? `Paused by the GitHub rate limit until ${hhmm(halt.until)}.`
          : `Background refresh is paused by the GitHub budget until ${hhmm(halt.until)}.`,
    }
  if (never.some((s) => s.syncing))
    return { title: 'Not fetched yet', why: 'The first sync of the followed repositories is still running.' }
  return null
}
