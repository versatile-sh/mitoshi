import { isPlainRecord } from '../../lib/record'
import { relative } from '../../lib/format'
import { asRecord, list, num, numOrNull, str, texts } from '../../model/read'

export type HookStatus = 'healthy' | 'stale' | 'misconfigured' | 'none'

export type RepoHook = {
  repo: string
  status: HookStatus
  lastDelivery: string | null
  accepted: number
  rejected: number
  mismatches: number
  lastMismatchAt: string | null
  pollIntervalS: number | null
}

export type WebhooksDoc = {
  configured: boolean
  canManage: boolean
  callbackUrl: string
  totals: { accepted: number; rejected: number; mismatches: number }
  repos: RepoHook[]
}

export type HookResult = {
  scope: string
  action: string
  hookId: number
  found: boolean
  active: boolean
  missingEvents: string[]
  lastStatus: string
  lastStatusCode: number
  pingSent: boolean
}

const statuses: readonly HookStatus[] = ['healthy', 'stale', 'misconfigured', 'none']

const readStatus = (v: unknown): HookStatus => statuses.find((s) => s === v) ?? 'none'

/** Reads the `/api/integrations/webhooks` body defensively; null when it is not a webhook health document. */
export const readWebhooks = (raw: unknown): WebhooksDoc | null => {
  if (!isPlainRecord(raw) || !Array.isArray(raw['repos'])) return null
  const totals = asRecord(raw['totals'])
  return {
    configured: raw['configured'] === true,
    canManage: raw['can_manage'] === true,
    callbackUrl: str(raw['callback_url']),
    totals: {
      accepted: num(totals['accepted']),
      rejected: num(totals['rejected']),
      mismatches: num(totals['signature_mismatches']),
    },
    repos: list(raw['repos']).map((r) => ({
      repo: str(r['repo']),
      status: readStatus(r['status']),
      lastDelivery: str(r['last_delivery']) || null,
      accepted: num(r['accepted']),
      rejected: num(r['rejected']),
      mismatches: num(r['signature_mismatches']),
      lastMismatchAt: str(r['last_mismatch_at']) || null,
      pollIntervalS: numOrNull(r['poll_interval_s']),
    })),
  }
}

/** Reads the body of a setup or verify call; null when it is not a hook result. */
export const readHookResult = (raw: unknown): HookResult | null => {
  if (!isPlainRecord(raw) || !isPlainRecord(raw['report'])) return null
  const report = raw['report']
  return {
    scope: str(raw['scope']),
    action: str(raw['action']),
    hookId: num(raw['hook_id']),
    found: report['found'] === true,
    active: report['active'] === true,
    missingEvents: texts(report['missing_events']),
    lastStatus: str(report['last_status']),
    lastStatusCode: num(report['last_status_code']),
    pingSent: raw['ping_sent'] === true,
  }
}

export const statusLabel: Record<HookStatus, string> = {
  healthy: 'Healthy',
  stale: 'Silent',
  misconfigured: 'Secret mismatch',
  none: 'No delivery',
}

export const statusTone = { healthy: 'ok', stale: 'warn', misconfigured: 'danger', none: 'neutral' } as const

const cadence = (s: number | null): string => {
  if (s === null || s <= 0) return 'polling paused'
  return s >= 90 ? `polling every ${Math.round(s / 60)} min` : `polling every ${Math.round(s)} s`
}

/** The hint of one repository: last delivery, counts, and the polling it falls back to. */
export const hookHint = (r: RepoHook, now: number): string => {
  const last = r.lastDelivery ? `last delivery ${relative(r.lastDelivery, now)}` : 'no delivery seen'
  const mismatch = r.mismatches > 0 ? `, ${r.mismatches} signature mismatches` : ''
  const rejected = r.rejected > 0 ? `, ${r.rejected} not applied` : ''
  const poll = r.status === 'healthy' ? `safety ${cadence(r.pollIntervalS)}` : cadence(r.pollIntervalS)
  return `${last}, ${r.accepted} accepted${rejected}${mismatch}, ${poll}`
}

/** One sentence that says what a setup or verify call found. */
export const resultLine = (r: HookResult): string => {
  if (!r.found) return `No webhook points at this server for ${r.scope}.`
  const parts = [r.action ? `Webhook ${r.action}` : 'Webhook found']
  if (!r.active) parts.push('inactive')
  if (r.missingEvents.length > 0) parts.push(`missing ${r.missingEvents.join(', ')}`)
  if (r.lastStatusCode > 0) parts.push(`last delivery answered ${r.lastStatusCode}`)
  if (r.pingSent) parts.push('ping sent')
  return `${parts.join(', ')}.`
}
