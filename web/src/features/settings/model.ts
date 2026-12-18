import { isPlainRecord } from '../../lib/record'
import { asRecord, str, type Json } from './read'

export type Threshold = {
  key: string
  value: number
  default: number
  min: number
  max: number
  minOpen: boolean
  integer: boolean
  custom: boolean
}

export type DetectorRow = { id: string; name: string; enabled: boolean; thresholds: Threshold[] }

export type SettingsDoc = {
  mode: string
  writable: boolean
  readOnlyReason: string
  file: string
  fileExists: boolean
  general: {
    repos: string[]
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
      rateRemaining: number | null
      rateLimit: number | null
      rateResetAt: string | null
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
}

const num = (v: unknown, fallback = 0): number => (typeof v === 'number' && Number.isFinite(v) ? v : fallback)

const numOrNull = (v: unknown): number | null => (typeof v === 'number' && Number.isFinite(v) ? v : null)

const list = (v: unknown): Json[] => (Array.isArray(v) ? v.filter(isPlainRecord) : [])

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []

const readThreshold = (t: Json): Threshold => ({
  key: str(t['key']),
  value: num(t['value']),
  default: num(t['default']),
  min: num(t['min']),
  max: num(t['max']),
  minOpen: t['min_open'] === true,
  integer: t['integer'] === true,
  custom: t['custom'] === true,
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
    general: {
      repos: strings(general['repos']),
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
        rateRemaining: numOrNull(gh['rate_remaining']),
        rateLimit: numOrNull(gh['rate_limit']),
        rateResetAt: str(gh['rate_reset_at']) || null,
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
  doc: SettingsDoc,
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
      const v = parseNumber(text)
      if (v === null) {
        if (t.custom) th[t.key] = null
      } else if (v !== t.value) th[t.key] = v
    }
    if (Object.keys(th).length > 0) entry.thresholds = th
    if (entry.enabled !== undefined || entry.thresholds) out[d.id] = entry
  }
  return out
}
