import { isPlainRecord } from '../../lib/record'

export const dataClasses = ['run_metadata', 'findings', 'diagnostics', 'log_excerpts', 'samples'] as const

export type DataClass = (typeof dataClasses)[number]

export const classCopy: Readonly<Record<DataClass, { label: string; hint: string }>> = {
  run_metadata: {
    label: 'Run metadata',
    hint: 'Repository, workflow, branch, status, timings and costs of runs.',
  },
  findings: { label: 'Findings', hint: 'What the detectors flagged, with their evidence and hints.' },
  diagnostics: { label: 'Diagnostics', hint: 'Failure diagnoses and fix prompts built from a failed run.' },
  log_excerpts: { label: 'Log excerpts', hint: 'Lines of job logs, after secret redaction.' },
  samples: { label: 'Samples', hint: 'Per-job and per-step resource samples of a run.' },
}

export type AiProvider = { id: string; kind: string; locality: string; models: string[] }

export type AiOperator = {
  enabled: boolean
  providers: AiProvider[]
  defaultProvider: string
  defaultModel: string
  userDayMicroUsd: number
  tenantDayMicroUsd: number
  maxToolCalls: number
  turnSeconds: number
  maxTurnTokens: number
  requestsPerMinute: number
  activeTurns: number
}

export type AiAudit = 'digest' | 'full'

export type AiSetting = {
  enabled: boolean
  provider: string
  model: string
  classes: string[]
  userDayMicroUsd: number
  tenantDayMicroUsd: number
  retentionDays: number
  audit: AiAudit
}

export type AiDoc = {
  tenant: string
  version: number
  setting: AiSetting
  operator: AiOperator
  classes: string[]
  retentionDefault: number
  retentionMax: number
}

const str = (v: unknown): string => (typeof v === 'string' ? v : '')

const int = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x) => typeof x === 'string') : [])

const rec = (v: unknown): Record<string, unknown> => (isPlainRecord(v) ? v : {})

const readProvider = (v: unknown): AiProvider[] => {
  const r = rec(v)
  return typeof r['id'] === 'string' && r['id'] !== ''
    ? [{ id: r['id'], kind: str(r['kind']), locality: str(r['locality']), models: strings(r['models']) }]
    : []
}

const readOperator = (v: unknown): AiOperator => {
  const o = rec(v)
  const def = rec(o['default'])
  const budgets = rec(o['budgets'])
  const limits = rec(o['limits'])
  return {
    enabled: o['enabled'] === true,
    providers: Array.isArray(o['providers']) ? o['providers'].flatMap(readProvider) : [],
    defaultProvider: str(def['provider']),
    defaultModel: str(def['model']),
    userDayMicroUsd: int(budgets['user_day_micro_usd']),
    tenantDayMicroUsd: int(budgets['tenant_day_micro_usd']),
    maxToolCalls: int(limits['max_tool_calls']),
    turnSeconds: int(limits['turn_seconds']),
    maxTurnTokens: int(limits['max_turn_tokens']),
    requestsPerMinute: int(limits['requests_per_minute']),
    activeTurns: int(limits['active_turns']),
  }
}

const readSetting = (v: unknown): AiSetting => {
  const s = rec(v)
  const budgets = rec(s['budgets'])
  return {
    enabled: s['enabled'] === true,
    provider: str(s['provider']),
    model: str(s['model']),
    classes: strings(s['classes']),
    userDayMicroUsd: int(budgets['user_day_micro_usd']),
    tenantDayMicroUsd: int(budgets['tenant_day_micro_usd']),
    retentionDays: int(s['retention_days']),
    audit: s['audit_content'] === 'full' ? 'full' : 'digest',
  }
}

/** Reads `GET /api/admin/ai`; null when the body is not a setting. */
export const readAiDoc = (body: unknown): AiDoc | null => {
  if (!isPlainRecord(body) || typeof body['version'] !== 'number') return null
  const retention = rec(body['retention_days'])
  return {
    tenant: str(body['tenant']),
    version: body['version'],
    setting: readSetting(body['setting']),
    operator: readOperator(body['operator']),
    classes: strings(body['classes']),
    retentionDefault: int(retention['default']) || 30,
    retentionMax: int(retention['max']) || 365,
  }
}

export type AiDraft = {
  enabled: boolean
  provider: string
  model: string
  classes: string[]
  userUsd: string
  tenantUsd: string
  retention: string
  audit: AiAudit
}

const MICRO = 1_000_000

/** Dollars as the text of a field: empty when the setting has no cap of its own and the operator's applies. */
export const usdText = (micro: number): string => (micro > 0 ? String(micro / MICRO) : '')

export const draftOf = (s: AiSetting): AiDraft => ({
  enabled: s.enabled,
  provider: s.provider,
  model: s.model,
  classes: [...s.classes],
  userUsd: usdText(s.userDayMicroUsd),
  tenantUsd: usdText(s.tenantDayMicroUsd),
  retention: String(s.retentionDays),
  audit: s.audit,
})

const parseUsd = (text: string): number | null => {
  const t = text.trim()
  if (t === '') return 0
  const n = Number(t)
  return Number.isFinite(n) && n >= 0 ? Math.round(n * MICRO) : null
}

const parseDays = (text: string): number | null => {
  const n = Number(text.trim())
  return text.trim() !== '' && Number.isInteger(n) ? n : null
}

export type AiPut = {
  version: number
  setting: {
    enabled: boolean
    provider: string
    model: string
    classes: string[]
    budgets: { user_day_micro_usd: number; tenant_day_micro_usd: number }
    retention_days: number
    audit_content: AiAudit
  }
}

/** The exact body of `PUT /api/admin/ai` for a draft, or null while a number field does not parse. */
export const toPut = (version: number, d: AiDraft): AiPut | null => {
  const user = parseUsd(d.userUsd)
  const tenant = parseUsd(d.tenantUsd)
  const days = parseDays(d.retention)
  if (user === null || tenant === null || days === null) return null
  return {
    version,
    setting: {
      enabled: d.enabled,
      provider: d.provider,
      model: d.model,
      classes: dataClasses.filter((c) => d.classes.includes(c)),
      budgets: { user_day_micro_usd: user, tenant_day_micro_usd: tenant },
      retention_days: days,
      audit_content: d.audit,
    },
  }
}

export const isDirty = (doc: AiDoc, d: AiDraft): boolean => {
  const next = toPut(doc.version, d)
  const base = toPut(doc.version, draftOf(doc.setting))
  return next === null || JSON.stringify(next) !== JSON.stringify(base)
}

/** A private provider keeps prompts inside the operator's network, so every data class reaches it. */
export const reachesAll = (operator: AiOperator, providerId: string): boolean =>
  operator.providers.find((p) => p.id === providerId)?.locality === 'private'

/** The models the operator offers for a provider. */
export const modelsOf = (operator: AiOperator, providerId: string): string[] =>
  operator.providers.find((p) => p.id === providerId)?.models ?? []

/** The model a provider switch lands on: the current one if offered, else the operator default if offered, else the first. */
export const modelAfterSwitch = (operator: AiOperator, providerId: string, current: string): string => {
  const models = modelsOf(operator, providerId)
  if (models.includes(current)) return current
  if (providerId === operator.defaultProvider && models.includes(operator.defaultModel))
    return operator.defaultModel
  return models[0] ?? ''
}

/** Micro-dollars as dollars for a line of text. */
export const microUsd = (micro: number): string => {
  const usd = micro / MICRO
  return usd < 0.01 && usd > 0 ? `$${usd.toFixed(4)}` : `$${usd.toFixed(2)}`
}

/** The organization the portal asks the server about; empty lets a server with one organization answer for it. */
export const tenantParam = (org: string, localOrg: string): string =>
  org === '' || org.toLowerCase() === localOrg ? '' : org.toLowerCase()

/** True when the problem of a rejected save says the stored setting moved on since it was read. */
export const isStale = (status: number, detail: string): boolean =>
  status === 409 && /changed since/i.test(detail)
