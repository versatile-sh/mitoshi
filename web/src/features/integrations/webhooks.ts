import { isPlainRecord } from '../../lib/record'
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
  /** What its webhook does not send; empty while nobody knows. */
  missingEvents: string[]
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
      missingEvents: texts(r['missing_events']),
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
