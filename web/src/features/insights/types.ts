import type { Finding, Metric, Severity } from '../../model/types'
import { isRecord } from '../../lib/record'
import { underWorkflow } from '../../lib/workflow'
import { numOrNull, str } from '../../model/read'

export type Trend = 'new' | 'rising' | 'falling' | 'steady'

export type WorstRun = { repo: string; run_id: number; attempt: number; url?: string; saving_s: number }

/** One detector at one location over many runs. Contract of `GET /api/findings`. */
export type FindingGroup = {
  detector: string
  target: string
  repo: string
  workflow: string
  title: string
  severity: Severity
  confidence: string
  count: number
  runs: number
  saving_s: number
  saving_usd: number
  per_week_s: number | null
  per_week_usd: number | null
  basis_days: number
  first_seen: string
  last_seen: string
  trend: Trend
  new?: boolean
  worst: WorstRun
  occurrence: Finding | null
}

/** The runs of one repository behind the findings: `unread` nobody analysed, `compared` belong to the week before last week. */
export type RepoCoverage = {
  repo: string
  analysed: number
  unread: number
  failed: number
  pending: number
  compared: number
}

export type FindingsCoverage = {
  runs_considered: number
  runs_analysed: number
  runs_failed: number
  runs_unread: number
  truncated: boolean
  pending: number
  compared: number
  comparing: number
  repos: RepoCoverage[]
}

/** The coverage of an answer that is not there yet. */
export const noCoverage: FindingsCoverage = {
  runs_considered: 0,
  runs_analysed: 0,
  runs_failed: 0,
  runs_unread: 0,
  truncated: false,
  pending: 0,
  compared: 0,
  comparing: 0,
  repos: [],
}

export type FindingsReport = {
  groups: FindingGroup[]
  totals: { findings: number; groups: number; saving_s: number; saving_usd: number }
  coverage: FindingsCoverage
}

export type Insight = {
  key: string
  detector: string
  target: string
  repo: string
  workflows: string[]
  title: string
  severity: Severity
  confidence: string
  count: number
  runs: number
  savingS: number
  savingUsd: number
  perWeekS: number | null
  perWeekUsd: number | null
  basisDays: number
  firstSeen: string
  lastSeen: string
  trend: Trend
  isNew: boolean
  worst: WorstRun
  occurrence: Finding | null
  impactS: number
}

export type DetectorGroup = {
  detector: string
  count: number
  repos: string[]
  severity: Severity
  seconds: number
  usd: number
  groups: FindingGroup[]
}

export type InsightTotals = { findings: number; detectors: number; seconds: number; usd: number }

const severities: ReadonlySet<string> = new Set(['critical', 'high', 'medium', 'low', 'info'])
const trends: ReadonlySet<string> = new Set(['new', 'rising', 'falling', 'steady'])

const isSeverity = (v: string): v is Severity => severities.has(v)

export const isFindingGroup = (v: unknown): v is FindingGroup =>
  isRecord(v) &&
  typeof v['detector'] === 'string' &&
  typeof v['target'] === 'string' &&
  typeof v['repo'] === 'string' &&
  typeof v['title'] === 'string' &&
  typeof v['severity'] === 'string' &&
  severities.has(v['severity']) &&
  typeof v['count'] === 'number' &&
  typeof v['runs'] === 'number' &&
  typeof v['saving_s'] === 'number' &&
  typeof v['saving_usd'] === 'number' &&
  typeof v['trend'] === 'string' &&
  trends.has(v['trend']) &&
  isRecord(v['worst']) &&
  typeof v['worst']['run_id'] === 'number'

const readMetrics = (v: unknown): Record<string, Metric> => {
  const out: Record<string, Metric> = {}
  if (!isRecord(v)) return out
  for (const [k, m] of Object.entries(v))
    if (isRecord(m) && typeof m['v'] === 'number' && typeof m['u'] === 'string')
      out[k] = { v: m['v'], u: m['u'] }
  return out
}

const readTexts = (v: unknown): Record<string, string> => {
  const out: Record<string, string> = {}
  if (!isRecord(v)) return out
  for (const [k, t] of Object.entries(v)) if (typeof t === 'string') out[k] = t
  return out
}

/** Reads the full finding of the worst occurrence of a group; null when the server sent none or a malformed one. */
export const readOccurrence = (v: unknown): Finding | null => {
  if (!isRecord(v) || typeof v['detector'] !== 'string' || typeof v['title'] !== 'string') return null
  const severity = v['severity']
  if (typeof severity !== 'string' || !isSeverity(severity)) return null
  const sev = isRecord(v['savings']) ? v['savings'] : {}
  const act = isRecord(v['action']) ? v['action'] : {}
  const untrusted = readTexts(v['untrusted'])
  const method = str(sev['method'])
  const rule = str(v['rule'])
  return {
    id: str(v['id']),
    detector: v['detector'],
    target: str(v['target']),
    ...(typeof v['job_id'] === 'number' ? { job_id: v['job_id'] } : {}),
    ...(typeof v['step'] === 'number' ? { step: v['step'] } : {}),
    title: v['title'],
    severity,
    confidence: str(v['confidence']),
    provisional: v['provisional'] === true,
    vs: str(v['vs']),
    ...(rule ? { rule } : {}),
    evidence: readMetrics(v['evidence']),
    savings: {
      seconds: numOrNull(sev['seconds']),
      usd: numOrNull(sev['usd']),
      ...(method ? { method } : {}),
    },
    action: { kind: str(act['kind']), text: str(act['text']) },
    ...(Object.keys(untrusted).length > 0 ? { untrusted } : {}),
  }
}

const readGroup = (g: FindingGroup): FindingGroup => ({
  ...underWorkflow(g),
  confidence: str(g.confidence),
  per_week_s: numOrNull(g.per_week_s),
  per_week_usd: numOrNull(g.per_week_usd),
  basis_days: numOrNull(g.basis_days) ?? 0,
  new: g.new === true,
  occurrence: readOccurrence(g.occurrence),
})

const readRepoCoverage = (v: unknown): RepoCoverage[] => {
  if (!isRecord(v) || typeof v['repo'] !== 'string') return []
  const n = (k: string): number => numOrNull(v[k]) ?? 0
  return [
    {
      repo: v['repo'],
      analysed: n('analysed'),
      unread: n('unread'),
      failed: n('failed'),
      pending: n('pending'),
      compared: n('compared'),
    },
  ]
}

const readCoverage = (v: unknown): FindingsCoverage => {
  const c = isRecord(v) ? v : {}
  const n = (k: string): number => numOrNull(c[k]) ?? 0
  return {
    runs_considered: n('runs_considered'),
    runs_analysed: n('runs_analysed'),
    runs_failed: n('runs_failed'),
    runs_unread: n('runs_unread'),
    truncated: c['truncated'] === true,
    pending: n('pending'),
    compared: n('compared'),
    comparing: n('comparing'),
    repos: Array.isArray(c['repos']) ? c['repos'].flatMap(readRepoCoverage) : [],
  }
}

/** Keeps the valid groups of a `/api/findings` body and derives the totals from them. */
export const readFindings = (body: unknown): FindingsReport => {
  const raw = isRecord(body) && Array.isArray(body['groups']) ? body['groups'] : []
  const groups = raw.filter(isFindingGroup).map(readGroup)
  return {
    groups,
    totals: {
      findings: groups.reduce((n, g) => n + g.count, 0),
      groups: groups.length,
      saving_s: groups.reduce((n, g) => n + g.saving_s, 0),
      saving_usd: groups.reduce((n, g) => n + g.saving_usd, 0),
    },
    coverage: readCoverage(isRecord(body) ? body['coverage'] : undefined),
  }
}

export const detectorNames: Record<string, string> = {
  PAR001: 'Shard imbalance',
  PAR002: 'Critical path',
  PAR004: 'Dominant step',
  PAR005: 'Duplicate work',
  PAR006: 'Queue time',
  QUE001: 'Queue wait p95',
  SET001: 'Setup overhead',
  CAC001: 'Cache miss',
  RES001: 'Underused runner',
  RES002: 'CPU saturation',
  RES003: 'Memory pressure',
  RES004: 'I/O bound',
  REL003: 'Timeout proximity',
  REG001: 'Regression against history',
  CST001: 'Cost',
  FAIL001: 'Failing tests',
  FAIL002: 'Lint failures',
  FAIL003: 'Build failures',
  FAIL004: 'Infrastructure failures',
  FAIL005: 'Dependency failures',
  FAIL006: 'Permission failures',
  FAIL007: 'Flaky failures',
  OPS001: 'Webhook delivery',
  OPS002: 'Queued or offline runners',
  VTC001: 'Hints of vtc',
}
