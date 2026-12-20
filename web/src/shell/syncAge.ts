import { useSyncQuery } from '../api/api'
import { useConfig } from '../app/config'
import { useScopeRepo } from '../app/route'
import { relativeShort } from '../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../lib/now'
import type { RepoSync } from '../model/types'
import { useActiveOrg } from '../features/workspace/org'

/** When the oldest repository in scope was last read from GitHub, in epoch ms; every repository when no scope is given. */
export const syncedAtOf = (syncs: RepoSync[] | undefined, scope: string | null): number | undefined => {
  const times = (syncs ?? [])
    .filter((r) => scope === null || r.repo.toLowerCase() === scope.toLowerCase())
    .flatMap((r) => (r.synced_at === null ? [] : [Date.parse(r.synced_at)]))
    .filter((t) => Number.isFinite(t))
  return times.length === 0 ? undefined : Math.min(...times)
}

/** The data age line of a local server: "Synced 12m ago", "Synced now" or "Not synced yet". */
export const syncAgeText = (at: number | undefined, now: number): string => {
  if (at === undefined) return 'Not synced yet'
  const short = relativeShort(new Date(at).toISOString(), now)
  return short === 'now' ? 'Synced now' : `Synced ${short} ago`
}

/** The age of the stored data in view, or null when the server does not report one (team and demo). */
export const useSyncAge = (): { at: number | undefined; text: string } | null => {
  const config = useConfig()
  const org = useActiveOrg()
  const scope = useScopeRepo()
  const sync = useSyncQuery({ org }, { skip: config.sync === undefined })
  const now = useNow(RELATIVE_TICK_MS)
  if (config.sync === undefined) return null
  const at = syncedAtOf(sync.data, scope)
  return { at, text: syncAgeText(at, now) }
}
