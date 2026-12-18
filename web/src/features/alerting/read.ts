import type { Severity } from '../../model/types'
import { asRecord, formatValue, isRecord, str, type Json } from '../settings/read'

const severities: readonly Severity[] = ['critical', 'high', 'medium', 'low', 'info']

const asSeverity = (v: unknown): Severity | null => severities.find((s) => s === v) ?? null

export type RuleRow = {
  id: string
  name: string
  description: string
  severity: Severity | null
  threshold: string
  enabled: boolean
}

export const readRules = (config: unknown): RuleRow[] | null => {
  const raw = asRecord(config)['rules']
  if (!Array.isArray(raw)) return null
  return raw.filter(isRecord).map((r, i) => {
    const key = str(r['threshold_key'])
    const value = r['threshold'] === undefined ? '' : formatValue(r['threshold'])
    return {
      id: str(r['id']) || `rule-${i + 1}`,
      name: str(r['name']),
      description: str(r['description']),
      severity: asSeverity(r['severity']),
      threshold: value ? (key ? `${key} ${value}` : value) : '',
      enabled: r['enabled'] !== false,
    }
  })
}

export const sinkKinds = ['step_summary', 'pr_comment', 'webhook', 'file'] as const
export type SinkKind = (typeof sinkKinds)[number]

export const sinkLabel: Record<SinkKind, string> = {
  step_summary: 'Step summary',
  pr_comment: 'Pull request comment',
  webhook: 'Webhook',
  file: 'File',
}

const asKind = (v: unknown): SinkKind | null => sinkKinds.find((k) => k === v) ?? null

export type Delivery = { at: string; ok: boolean }

export type SinkRow = {
  id: string
  kind: SinkKind | null
  kindText: string
  target: string
  enabled: boolean
  last: Delivery | null
}

const readDelivery = (v: unknown): Delivery | null => {
  if (!isRecord(v) || typeof v['at'] !== 'string' || Number.isNaN(Date.parse(v['at']))) return null
  return { at: v['at'], ok: v['status'] === 'ok' }
}

export const readSinks = (config: unknown): SinkRow[] | null => {
  const raw = asRecord(config)['sinks']
  if (!Array.isArray(raw)) return null
  return raw.filter(isRecord).map((s: Json, i) => {
    const kind = asKind(s['kind'])
    return {
      id: str(s['id']) || `sink-${i + 1}`,
      kind,
      kindText: kind ? sinkLabel[kind] : str(s['kind']) || 'Unknown',
      target: str(s['target']),
      enabled: s['enabled'] !== false,
      last: readDelivery(s['last_delivery']),
    }
  })
}
