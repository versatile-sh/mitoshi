import type { Tone } from '../../ui'
import { isRecord, str } from '../settings/read'

export type AuditEntry = { t: string; actor: string; action: string; target: string; detail?: string }

export type AuditCategory = 'all' | 'denied' | 'reads' | 'signin' | 'admin'

export const readAudit = (body: unknown): AuditEntry[] => {
  if (!Array.isArray(body)) return []
  const entries: AuditEntry[] = []
  for (const v of body) {
    if (!isRecord(v) || typeof v['t'] !== 'string' || Number.isNaN(Date.parse(v['t']))) continue
    const detail = str(v['detail'])
    entries.push({
      t: v['t'],
      actor: str(v['actor']),
      action: str(v['action']),
      target: str(v['target']),
      ...(detail ? { detail } : {}),
    })
  }
  return entries.toSorted((a, b) => Date.parse(b.t) - Date.parse(a.t))
}

export const isDenied = (e: AuditEntry): boolean =>
  e.detail?.startsWith('deny') === true || /failed|refused/.test(e.action)

const isSignIn = (e: AuditEntry): boolean => /^(login|link|logout)/.test(e.action)

const isRead = (e: AuditEntry): boolean => /^(read_|export)/.test(e.action)

export const categoryOf = (e: AuditEntry): Exclude<AuditCategory, 'all' | 'denied'> =>
  isRead(e) ? 'reads' : isSignIn(e) ? 'signin' : 'admin'

const matches = (e: AuditEntry, category: AuditCategory): boolean =>
  category === 'all' || (category === 'denied' ? isDenied(e) : categoryOf(e) === category)

export const filterAudit = (entries: AuditEntry[], category: AuditCategory, search: string): AuditEntry[] => {
  const q = search.trim().toLowerCase()
  return entries.filter(
    (e) =>
      matches(e, category) &&
      (!q || [e.actor, e.action, e.target, e.detail ?? ''].some((s) => s.toLowerCase().includes(q))),
  )
}

export const categoryCounts = (entries: AuditEntry[]): Record<AuditCategory, number> => ({
  all: entries.length,
  denied: entries.filter(isDenied).length,
  reads: entries.filter((e) => matches(e, 'reads')).length,
  signin: entries.filter((e) => matches(e, 'signin')).length,
  admin: entries.filter((e) => matches(e, 'admin')).length,
})

const categoryTone: Record<ReturnType<typeof categoryOf>, Tone> = {
  reads: 'ok',
  signin: 'info',
  admin: 'accent',
}

export const actionTone = (e: AuditEntry): Tone => (isDenied(e) ? 'danger' : categoryTone[categoryOf(e)])

export const stamp = (iso: string): string => iso.slice(0, 19).replace('T', ' ')
