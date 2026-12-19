import type { RepoSync } from '../../model/types'

/** When polling resumes, if any repository is paused to protect the GitHub quota: the latest `paused_until` among them. */
export const pausedUntil = (syncs: readonly RepoSync[] | undefined): Date | null => {
  let latest: Date | null = null
  for (const s of syncs ?? []) {
    if (s.stale !== 'budget' || s.paused_until === undefined) continue
    const at = new Date(s.paused_until)
    if (!Number.isNaN(at.getTime()) && (latest === null || at > latest)) latest = at
  }
  return latest
}

/** The freshness line shown while polling is paused, with the resume time as HH:MM in the local time zone. */
export const pausedLine = (until: Date): string =>
  `Paused to protect your GitHub quota until ${until.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })}. Showing the stored runs.`
