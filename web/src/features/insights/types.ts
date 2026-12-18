import type { Finding, Severity } from '../../model/types'

export type RunTarget = { repo: string; id: number; attempt: number }

export type InsightFinding = Finding & { repo: string; run_id: number; attempt: number }

export type InsightData = { findings: InsightFinding[]; analysed: number; failed: number }

export type DetectorGroup = {
  detector: string
  count: number
  repos: string[]
  severity: Severity
  seconds: number
  usd: number
  findings: InsightFinding[]
}

export type InsightTotals = { findings: number; detectors: number; seconds: number; usd: number }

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
