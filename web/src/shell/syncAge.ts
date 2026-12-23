import { useSyncQuery } from '../api/api'
import { useConfig } from '../app/config'
import { useHeldRepos } from '../app/pageFilters'
import { lastLook } from '../app/refresh'
import { useExternalStore } from '../lib/externalStore'
import { relativeShort } from '../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../lib/now'
import { sameRepo } from '../lib/workspace'
import type { RepoSync } from '../model/types'
import { useActiveOrg } from '../features/workspace/org'

/** When the oldest repository in view was last read from GitHub, in epoch ms: one of those the page is `held` to, of every one when it is held to none. */
export const syncedAtOf = (syncs: RepoSync[] | undefined, held: readonly string[]): number | undefined => {
  const times = (syncs ?? [])
    .filter((r) => held.length === 0 || held.some((h) => sameRepo(h, r.repo)))
    .flatMap((r) => (r.synced_at === null ? [] : [Date.parse(r.synced_at)]))
    .filter((t) => Number.isFinite(t))
  return times.length === 0 ? undefined : Math.min(...times)
}

/** When what the page is about was last checked with GitHub: the runs in view, or the open run or pull request that was looked at after them. */
export const checkedAtOf = (
  syncs: RepoSync[] | undefined,
  held: readonly string[],
  look: { repo: string; at: number } | null,
): number | undefined => {
  const synced = syncedAtOf(syncs, held)
  const looked = look !== null && held.length === 1 && held.some((h) => sameRepo(h, look.repo))
  return looked ? Math.max(look.at, synced ?? 0) : synced
}

/** The data age line of a local server: "Synced 12m ago", "Synced now" or "Not synced yet". */
export const syncAgeText = (at: number | undefined, now: number): string => {
  if (at === undefined) return 'Not synced yet'
  const short = relativeShort(new Date(at).toISOString(), now)
  return short === 'now' ? 'Synced now' : `Synced ${short} ago`
}

/** The age of the stored data in view, that of the repositories a page shows alone, or null when the server does not report one (team and demo). */
export const useSyncAge = (): { at: number | undefined; text: string } | null => {
  const config = useConfig()
  const org = useActiveOrg()
  const held = useHeldRepos()
  const sync = useSyncQuery({ org }, { skip: config.sync === undefined })
  const look = useExternalStore(lastLook)
  const now = useNow(RELATIVE_TICK_MS)
  if (config.sync === undefined) return null
  const at = checkedAtOf(sync.data, held, look)
  return { at, text: syncAgeText(at, now) }
}
