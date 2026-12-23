import { plural } from '../../lib/format'
import { isPlainRecord } from '../../lib/record'
import { str } from '../../model/read'

export type AuditEntry = {
  seq: number
  tenant: string
  t: string
  actor: string
  /** The address behind an actor that is only an id, while that person is signed in. */
  name?: string
  action: string
  target: string
  detail?: string
  decision: 'allow' | 'deny' | ''
  hash: string
}

export type AuditPageData = { entries: AuditEntry[]; next: string; more: boolean }

export type TenantChain = {
  tenant: string
  ok: boolean
  entries: number
  anchored: boolean
  brokenSeq: number
  reason: string
}

export type ChainReport = { ok: boolean; tenants: TenantChain[] }

/** The organization whose log it is; what belongs to none stands in the log of the server. */
export const tenantName = (tenant: string): string => (tenant === '_system' ? 'this server' : tenant)

const int = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

const readEntry = (v: unknown): AuditEntry | null => {
  if (!isPlainRecord(v) || typeof v['t'] !== 'string' || Number.isNaN(Date.parse(v['t']))) return null
  const detail = str(v['detail'])
  const name = str(v['name'])
  const decision = v['decision'] === 'allow' || v['decision'] === 'deny' ? v['decision'] : ''
  return {
    seq: int(v['seq']),
    tenant: str(v['tenant']),
    t: v['t'],
    actor: str(v['actor']),
    ...(name ? { name } : {}),
    action: str(v['action']),
    target: str(v['target']),
    ...(detail ? { detail } : {}),
    decision,
    hash: str(v['hash']),
  }
}

/** Reads one page of the audit endpoint, dropping rows without a valid time. */
export const readAuditPage = (body: unknown): AuditPageData => {
  if (!isPlainRecord(body) || !Array.isArray(body['entries'])) return { entries: [], next: '', more: false }
  const entries = body['entries'].map(readEntry).filter((e): e is AuditEntry => e !== null)
  return { entries, next: str(body['next']), more: body['more'] === true }
}

/** Reads the chain verification report. */
export const readChain = (body: unknown): ChainReport | null => {
  if (!isPlainRecord(body) || !Array.isArray(body['tenants'])) return null
  const tenants = body['tenants'].filter(isPlainRecord).map((t): TenantChain => ({
    tenant: str(t['tenant']),
    ok: t['ok'] === true,
    entries: int(t['entries']),
    anchored: t['anchored'] === true,
    brokenSeq: int(t['broken_seq']),
    reason: str(t['reason']),
  }))
  return { ok: body['ok'] === true && tenants.every((t) => t.ok), tenants }
}

const has = (text: string, part: string | undefined): boolean =>
  text.toLowerCase().includes((part ?? '').toLowerCase())

/** Whether an event is one of those asked for, as the server decides it; the sample data has no server that does. */
export const fits = (e: AuditEntry, asked: Readonly<Record<string, string>>): boolean => {
  const { actor, action, decision, resource, since, until } = asked
  const at = Date.parse(e.t)
  return (
    (has(e.actor, actor) || has(e.name ?? '', actor)) &&
    has(e.target, resource) &&
    (!action || e.action === action) &&
    (!decision || e.decision === decision) &&
    (!since || at >= Date.parse(since)) &&
    (!until || at < Date.parse(until))
  )
}

export type ChainLook = { broken: boolean; text: string; why: string }

/** What the check of the log found: whether every entry still fits the one before it. */
export const chainLook = (r: ChainReport | null | undefined): ChainLook => {
  if (r === undefined) return { broken: false, text: 'Checking that nothing was changed', why: '' }
  if (r === null)
    return { broken: false, text: 'This server does not say whether the log was changed', why: '' }
  const bad = r.tenants.find((t) => !t.ok)
  if (bad || !r.ok)
    return {
      broken: true,
      text: bad
        ? `Entry ${bad.brokenSeq} of ${tenantName(bad.tenant)} does not fit the one before it`
        : 'The entries do not fit together',
      why: `Somebody changed or removed an entry outside of Mitoshi${bad?.reason ? `: ${bad.reason}` : ''}.`,
    }
  const entries = r.tenants.reduce((n, t) => n + t.entries, 0)
  const cut = r.tenants.some((t) => t.anchored)
    ? ' The oldest ones were deleted when their time was over.'
    : ''
  return {
    broken: false,
    text: `Nothing was changed: ${plural(entries, 'entry fits', 'entries fit')} together`,
    why: `Each entry holds the hash of the one before it, so a change or a gap would show here.${cut}`,
  }
}
