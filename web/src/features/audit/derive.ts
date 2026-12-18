import type { Tone } from '../../ui'
import { str } from '../settings/read'
import { isPlainRecord } from '../../lib/record'

export type AuditEntry = {
  seq: number
  tenant: string
  t: string
  actor: string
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

const int = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

const readEntry = (v: unknown): AuditEntry | null => {
  if (!isPlainRecord(v) || typeof v['t'] !== 'string' || Number.isNaN(Date.parse(v['t']))) return null
  const detail = str(v['detail'])
  const decision = v['decision'] === 'allow' || v['decision'] === 'deny' ? v['decision'] : ''
  return {
    seq: int(v['seq']),
    tenant: str(v['tenant']),
    t: v['t'],
    actor: str(v['actor']),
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

export type ChainLook = { tone: Tone; label: string; title: string }

/** The badge a chain report earns: intact with its size, or broken with the first bad row. */
export const chainLook = (r: ChainReport | null | undefined): ChainLook => {
  if (r === undefined) return { tone: 'neutral', label: 'Verifying chain', title: 'Checking the hash chain.' }
  if (r === null)
    return { tone: 'neutral', label: 'Chain unknown', title: 'The server sent no chain report.' }
  const bad = r.tenants.find((t) => !t.ok)
  if (bad)
    return {
      tone: 'danger',
      label: `Chain broken at #${bad.brokenSeq}`,
      title: `${bad.tenant}: ${bad.reason || 'a row does not match its hash'}`,
    }
  const rows = r.tenants.reduce((n, t) => n + t.entries, 0)
  const anchored = r.tenants.some((t) => t.anchored)
  return {
    tone: 'ok',
    label: `Chain intact · ${rows}`,
    title: anchored
      ? 'Every row links to the one before it. Older rows were removed by retention.'
      : 'Every row links to the one before it.',
  }
}

export const isDenied = (e: AuditEntry): boolean => e.decision === 'deny' || /failed|refused/.test(e.action)

export const actionTone = (e: AuditEntry): Tone =>
  isDenied(e)
    ? 'danger'
    : e.decision === 'allow'
      ? 'ok'
      : /^(login|link|logout)/.test(e.action)
        ? 'info'
        : 'accent'

export const stamp = (iso: string): string => iso.slice(0, 19).replace('T', ' ')
