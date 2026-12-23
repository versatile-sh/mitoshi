import { isPlainRecord } from '../../lib/record'
import type { RuleSpec, SinkPatch } from '../alerting/types'
import { asRecord, list, num, numOrNull, str, texts as strings, type Json } from '../../model/read'

export type Threshold = {
  key: string
  label: string
  help: string
  unit: string
  low: number
  high: number
  idle: boolean
  value: number
  default: number
  min: number
  max: number
  minOpen: boolean
  integer: boolean
  custom: boolean
}

export type DetectorRow = {
  id: string
  name: string
  category: string
  summary: string
  describes: boolean
  fixed: string
  enabled: boolean
  thresholds: Threshold[]
}

/** What the server knows of its configuration file: what is in force, what waits for a start, and what is wrong with the file. */
export type ConfigState = {
  file: string
  digest: string
  loadedAt: string
  changed: string[]
  restart: { key: string; why: string }[]
  flags: { key: string; flag: string }[]
  errors: { line: number; message: string }[]
  failedAt: string
}

export type SettingsDoc = {
  mode: string
  writable: boolean
  readOnlyReason: string
  file: string
  fileExists: boolean
  config: ConfigState
  general: {
    repos: string[]
    /** Followed because the token can read them, and not because somebody named them. */
    found: string[]
    canFollow: boolean
    polling: { fastS: number; slowS: number; maxS: number }
    history: { value: number; default: number; min: number; max: number }
  }
  detectors: DetectorRow[]
  data: {
    store: { kind: string; path: string }
    retention: {
      runsDays: number
      samplesDays: number
      logsDays: number
      auditDays: number
      e2eDays: number
      enforced: boolean
    } | null
    caches: { name: string; entries: number; ttlS: number }[]
  }
  tokens: {
    github: {
      source: string
      configured: boolean
      scopes: string[]
      scopesKnown: boolean
      /** What came of the reads so far, by the right that each needs, for a token whose scopes GitHub does not tell. */
      reads: { right: string; worked: boolean }[]
      rateRemaining: number | null
      rateLimit: number | null
      rateResetAt: string | null
      noLimit: boolean
      error: string
    }
    ingest: { configured: boolean; path: string; canRotate: boolean }
  }
}

export type SettingsPatch = {
  general?: {
    repos?: { add?: string[]; remove?: string[] }
    polling?: { fast_s?: number; slow_s?: number }
    history_runs?: number
  }
  detectors?: Record<string, { enabled?: boolean; thresholds?: Record<string, number | null> }>
  rules?: Record<string, RuleSpec | null>
  sinks?: Record<string, SinkPatch | null>
}

/** What a detector needs so that its numbers can be tuned. */
export type Tunable = Pick<DetectorRow, 'id' | 'enabled' | 'thresholds'>

/** Reads a threshold of the settings or of the alerting. */
export const readThreshold = (t: Json): Threshold => ({
  key: str(t['key']),
  label: str(t['label']) || str(t['key']),
  help: str(t['help']),
  unit: str(t['unit']),
  low: num(t['low']),
  high: num(t['high']),
  idle: t['idle'] === true,
  value: num(t['value']),
  default: num(t['default']),
  min: num(t['min']),
  max: num(t['max']),
  minOpen: t['min_open'] === true,
  integer: t['integer'] === true,
  custom: t['custom'] === true,
})

const units: Record<string, string> = {
  s: 'seconds',
  x: 'times',
  share: '%',
  usd: 'USD',
}

const PERCENT = 100
const DECIMALS = 6
const NO_LIMIT = 1_000_000

const scaleOf = (t: Pick<Threshold, 'unit'>): number => (t.unit === 'share' ? PERCENT : 1)

/** A value of a threshold as its box shows it: a share reads as a percentage. */
export const shownValue = (t: Pick<Threshold, 'unit'>, value: number): string =>
  String(Number((value * scaleOf(t)).toFixed(DECIMALS)))

/** The value that the text of a box stands for, or null when it is not a number. */
export const typedValue = (t: Pick<Threshold, 'unit'>, text: string): number | null => {
  const v = parseNumber(text)
  return v === null ? null : v / scaleOf(t)
}

/** The unit of a threshold in words and the range that makes sense for it. */
export const thresholdText = (t: Threshold): { unit: string; range: string } => ({
  unit: units[t.unit] ?? t.unit,
  range: `${shownValue(t, t.low)} to ${shownValue(t, t.high)}`,
})

/** What is wrong with the text typed for a threshold; empty when the server takes it, and an empty box is the default. */
export const thresholdError = (t: Threshold, text: string): string => {
  if (text.trim() === '') return ''
  const v = typedValue(t, text)
  if (v === null) return 'Type a number.'
  if (t.integer && !Number.isInteger(v)) return 'Only whole numbers.'
  if (t.max <= t.min) return ''
  const low = shownValue(t, t.min)
  if (t.minOpen ? v > t.min && v <= t.max : v >= t.min && v <= t.max) return ''
  if (t.max >= NO_LIMIT) return t.minOpen ? `More than ${low}.` : `${low} or more.`
  return t.minOpen
    ? `More than ${low}, at most ${shownValue(t, t.max)}.`
    : `From ${low} to ${shownValue(t, t.max)}.`
}

/** The thresholds that do something for this detector, or that somebody set. */
export const shownThresholds = (d: Pick<DetectorRow, 'thresholds'>): Threshold[] =>
  d.thresholds.filter((t) => !t.idle || t.custom)

const BUDGET = 'budget_usd'

/** True for a detector that says something about every run and never raises a finding, which it only does with a budget. */
export const informsOnly = (
  d: Pick<DetectorRow, 'describes' | 'thresholds'>,
  change?: Record<string, number | null>,
): boolean =>
  d.describes &&
  !(change !== undefined && BUDGET in change) &&
  !d.thresholds.some((t) => t.key === BUDGET && t.value > 0)

const readConfigState = (c: Json): ConfigState => ({
  file: str(c['file']),
  digest: str(c['digest']),
  loadedAt: str(c['loaded_at']),
  changed: strings(c['changed']),
  restart: list(c['restart']).map((r) => ({ key: str(r['key']), why: str(r['why']) })),
  flags: list(c['flags']).map((f) => ({ key: str(f['key']), flag: str(f['flag']) })),
  errors: list(c['errors']).map((e) => ({ line: num(e['line']), message: str(e['message']) })),
  failedAt: str(c['failed_at']),
})

/** Reads the `/api/settings` body defensively; null when the body is not a settings document. */
export const readSettings = (raw: unknown): SettingsDoc | null => {
  if (!isPlainRecord(raw) || !isPlainRecord(raw['general']) || !Array.isArray(raw['detectors'])) return null
  const general = asRecord(raw['general'])
  const polling = asRecord(general['polling'])
  const hist = asRecord(general['history_runs'])
  const data = asRecord(raw['data'])
  const store = asRecord(data['store'])
  const retention = isPlainRecord(data['retention']) ? data['retention'] : null
  const tokens = asRecord(raw['tokens'])
  const gh = asRecord(tokens['github'])
  const ingest = asRecord(tokens['ingest'])
  return {
    mode: str(raw['mode']),
    writable: raw['writable'] === true,
    readOnlyReason: str(raw['read_only_reason']),
    file: str(raw['file']),
    fileExists: raw['file_exists'] === true,
    config: readConfigState(asRecord(raw['config'])),
    general: {
      repos: strings(general['repos']),
      found: strings(general['found']),
      canFollow: general['can_follow'] === true,
      polling: {
        fastS: num(polling['fast_s']),
        slowS: num(polling['slow_s']),
        maxS: num(polling['max_s'], 3600),
      },
      history: {
        value: num(hist['value']),
        default: num(hist['default']),
        min: num(hist['min'], 1),
        max: num(hist['max'], 100),
      },
    },
    detectors: list(raw['detectors']).map((d) => ({
      id: str(d['id']),
      name: str(d['name']) || str(d['id']),
      category: str(d['category']),
      summary: str(d['summary']),
      describes: d['describes'] === true,
      fixed: str(d['fixed']),
      enabled: d['enabled'] !== false,
      thresholds: list(d['thresholds']).map(readThreshold),
    })),
    data: {
      store: { kind: str(store['kind']) || 'memory', path: str(store['path']) },
      retention: retention
        ? {
            runsDays: num(retention['runs_days']),
            samplesDays: num(retention['samples_days']),
            logsDays: num(retention['logs_days']),
            auditDays: num(retention['audit_days']),
            e2eDays: num(retention['e2e_days']),
            enforced: retention['enforced'] === true,
          }
        : null,
      caches: list(data['caches']).map((c) => ({
        name: str(c['name']),
        entries: num(c['entries']),
        ttlS: num(c['ttl_s']),
      })),
    },
    tokens: {
      github: {
        source: str(gh['source']) || 'none',
        configured: gh['configured'] === true,
        scopes: strings(gh['scopes']),
        scopesKnown: gh['scopes_known'] === true,
        reads: list(gh['reads']).map((r) => ({ right: str(r['right']), worked: r['worked'] === true })),
        rateRemaining: numOrNull(gh['rate_remaining']),
        rateLimit: numOrNull(gh['rate_limit']),
        rateResetAt: str(gh['rate_reset_at']) || null,
        noLimit: gh['no_limit'] === true,
        error: str(gh['error']),
      },
      ingest: {
        configured: ingest['configured'] === true,
        path: str(ingest['path']),
        canRotate: ingest['can_rotate'] === true,
      },
    },
  }
}

/** Field path to message, read from the `errors` list of a validation problem; empty for any other error. */
export const fieldErrors = (error: unknown): Record<string, string> => {
  const data = isPlainRecord(error) ? error['data'] : null
  const items = isPlainRecord(data) && Array.isArray(data['errors']) ? data['errors'] : []
  const out: Record<string, string> = {}
  for (const e of items) {
    if (isPlainRecord(e) && typeof e['field'] === 'string' && typeof e['message'] === 'string')
      out[e['field']] ??= e['message']
  }
  return out
}

export type DetectorDraft = { enabled?: boolean; thresholds: Record<string, string> }

export const parseNumber = (text: string): number | null => {
  const t = text.trim()
  if (t === '') return null
  const v = Number(t)
  return Number.isFinite(v) ? v : null
}

/** The patch that turns `doc` into the draft: only detectors whose switch or thresholds differ; an empty box resets the key. */
export const detectorPatch = (
  doc: { detectors: readonly Tunable[] },
  drafts: Record<string, DetectorDraft>,
): NonNullable<SettingsPatch['detectors']> => {
  const out: NonNullable<SettingsPatch['detectors']> = {}
  for (const d of doc.detectors) {
    const draft = drafts[d.id]
    if (!draft) continue
    const entry: { enabled?: boolean; thresholds?: Record<string, number | null> } = {}
    if (draft.enabled !== undefined && draft.enabled !== d.enabled) entry.enabled = draft.enabled
    const th: Record<string, number | null> = {}
    for (const t of d.thresholds) {
      const text = draft.thresholds[t.key]
      if (text === undefined) continue
      const v = typedValue(t, text)
      if (v === null) {
        if (t.custom) th[t.key] = null
      } else if (v !== t.value) th[t.key] = v
    }
    if (Object.keys(th).length > 0) entry.thresholds = th
    if (entry.enabled !== undefined || entry.thresholds) out[d.id] = entry
  }
  return out
}
