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

const fieldsOf = (d: AiDraft): Record<string, string> => ({
  enabled: String(d.enabled),
  provider: d.provider,
  model: d.model,
  classes: dataClasses.filter((c) => d.classes.includes(c)).join(),
  userUsd: String(parseUsd(d.userUsd)),
  tenantUsd: String(parseUsd(d.tenantUsd)),
  retention: String(parseDays(d.retention)),
  audit: d.audit,
})

/** The names of the fields that differ from the saved setting. */
export const changedFields = (doc: AiDoc, d: AiDraft): string[] => {
  const base = fieldsOf(draftOf(doc.setting))
  return Object.entries(fieldsOf(d)).flatMap(([k, v]) => (v === base[k] ? [] : [k]))
}

const budgetError = (text: string, limit: number): string => {
  const v = parseUsd(text)
  if (v === null) return 'Type an amount in US dollars, or leave it empty.'
  return limit > 0 && v > limit ? `At most ${limit / MICRO}, the budget of this server.` : ''
}

/** What is wrong with the number fields of a draft, by field; empty when all of them can be sent. */
export const draftErrors = (doc: AiDoc, d: AiDraft): Partial<Record<keyof AiDraft, string>> => {
  const { userDayMicroUsd, tenantDayMicroUsd } = doc.operator
  const days = parseDays(d.retention)
  const found = {
    userUsd: budgetError(d.userUsd, userDayMicroUsd),
    tenantUsd: budgetError(d.tenantUsd, tenantDayMicroUsd),
    retention:
      days === null || days < 1 || days > doc.retentionMax ? `From 1 to ${doc.retentionMax} days.` : '',
    model: d.enabled && (d.provider === '' || d.model === '') ? 'Choose the model that answers.' : '',
  }
  return Object.fromEntries(Object.entries(found).filter(([, text]) => text !== ''))
}

/** A private provider keeps prompts inside the operator's network, so every data class reaches it. */
export const reachesAll = (operator: AiOperator, providerId: string): boolean =>
  operator.providers.find((p) => p.id === providerId)?.locality === 'private'

export type ModelChoice = { value: string; text: string; provider: string; model: string }

/** The value of a model in the list, which names its provider too. */
export const modelChoice = (provider: string, model: string): string =>
  model === '' ? '' : `${provider} / ${model}`

/** Every model the operator offers, under the name of its provider. */
export const modelChoices = (operator: AiOperator): ModelChoice[] =>
  operator.providers.flatMap((p) =>
    p.models.map((model) => ({
      value: modelChoice(p.id, model),
      text: modelChoice(p.id, model),
      provider: p.id,
      model,
    })),
  )

/** Where the questions go with a provider, in one sentence. */
export const localityText = (locality: string): string =>
  locality === 'private'
    ? 'Questions stay in the network of this server.'
    : locality === 'external'
      ? 'Questions leave the network of this server.'
      : 'It is not known where the questions go.'

/** The organization the portal asks the server about; empty lets a server with one organization answer for it. */
export const tenantParam = (org: string, localOrg: string): string =>
  org === '' || org.toLowerCase() === localOrg ? '' : org.toLowerCase()

/** True when the problem of a rejected save says the stored setting moved on since it was read. */
export const isStale = (status: number, detail: string): boolean =>
  status === 409 && /changed since/i.test(detail)
