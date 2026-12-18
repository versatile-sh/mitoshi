import type { Severity } from '../../model/types'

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
  count: number
  runs: number
  saving_s: number
  saving_usd: number
  first_seen: string
  last_seen: string
  trend: Trend
  worst: WorstRun
}

export type FindingsCoverage = {
  runs_considered: number
  runs_analysed: number
  runs_failed: number
  truncated: boolean
}

export type FindingsReport = {
  groups: FindingGroup[]
  totals: { findings: number; groups: number; saving_s: number; saving_usd: number }
  coverage: FindingsCoverage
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

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const severities: ReadonlySet<string> = new Set(['critical', 'high', 'medium', 'low', 'info'])
const trends: ReadonlySet<string> = new Set(['new', 'rising', 'falling', 'steady'])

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

const readCoverage = (v: unknown): FindingsCoverage => {
  const c = isRecord(v) ? v : {}
  const n = (k: string): number => (typeof c[k] === 'number' ? c[k] : 0)
  return {
    runs_considered: n('runs_considered'),
    runs_analysed: n('runs_analysed'),
    runs_failed: n('runs_failed'),
    truncated: c['truncated'] === true,
  }
}

/** Keeps the valid groups of a `/api/findings` body and derives the totals from them. */
export const readFindings = (body: unknown): FindingsReport => {
  const raw = isRecord(body) && Array.isArray(body['groups']) ? body['groups'] : []
  const groups = raw.filter(isFindingGroup)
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
  SET001: 'Setup overhead',
  CAC001: 'Cache miss',
  RES001: 'Underused runner',
  RES002: 'CPU saturation',
  RES003: 'Memory pressure',
  RES004: 'I/O bound',
  REL003: 'Timeout proximity',
  REG001: 'Regression against history',
  CST001: 'Cost',
}
