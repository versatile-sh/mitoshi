import type { Finding, RunSummary, Severity } from '../model/types'
import { isRunSummaries } from '../model/guards'
import type { Failure, FailureKind } from '../features/diagnosis/types'
import { isFindingGroup } from '../features/insights/types'
import type { FindingGroup } from '../features/insights/types'

export type InsightResult = { groups: FindingGroup[]; analysed?: number }
export type FindingResult = { findings: Finding[] }
export type DiagnosisResult = { run: { repo: string; id: number; attempt: number }; failures: Failure[] }
export type RunSummaryResult = { runs: RunSummary[] }
export type TrendTone = 'neutral' | 'ok' | 'warn' | 'danger'
export type TrendSeriesResult = { label: string; values: number[]; mark?: number; tone?: TrendTone }

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)

const severities: ReadonlySet<string> = new Set<Severity>(['critical', 'high', 'medium', 'low', 'info'])

const failureKinds: ReadonlySet<string> = new Set<FailureKind>([
  'test',
  'lint',
  'build',
  'timeout',
  'cancelled',
  'infra',
  'dependency',
  'permission',
  'unknown',
  'gate',
])

const trendTones: ReadonlySet<string> = new Set<TrendTone>(['neutral', 'ok', 'warn', 'danger'])

const isFinding = (v: unknown): v is Finding =>
  isRecord(v) &&
  typeof v['id'] === 'string' &&
  typeof v['detector'] === 'string' &&
  typeof v['title'] === 'string' &&
  typeof v['severity'] === 'string' &&
  severities.has(v['severity']) &&
  isRecord(v['savings']) &&
  isRecord(v['action']) &&
  typeof v['action']['text'] === 'string'

const isFailure = (v: unknown): v is Failure =>
  isRecord(v) &&
  typeof v['id'] === 'string' &&
  isNumber(v['job_id']) &&
  typeof v['kind'] === 'string' &&
  failureKinds.has(v['kind']) &&
  typeof v['title'] === 'string' &&
  typeof v['message'] === 'string' &&
  typeof v['hint'] === 'string' &&
  (v['excerpt'] === null || v['excerpt'] === undefined || Array.isArray(v['excerpt']))

export const isInsightResult = (v: unknown): v is InsightResult =>
  isRecord(v) &&
  Array.isArray(v['groups']) &&
  v['groups'].every(isFindingGroup) &&
  (v['analysed'] === undefined || isNumber(v['analysed']))

export const isFindingResult = (v: unknown): v is FindingResult =>
  isRecord(v) && Array.isArray(v['findings']) && v['findings'].every(isFinding)

export const isDiagnosisResult = (v: unknown): v is DiagnosisResult =>
  isRecord(v) &&
  isRecord(v['run']) &&
  typeof v['run']['repo'] === 'string' &&
  isNumber(v['run']['id']) &&
  isNumber(v['run']['attempt']) &&
  Array.isArray(v['failures']) &&
  v['failures'].every(isFailure)

export const isRunSummaryResult = (v: unknown): v is RunSummaryResult =>
  isRecord(v) && isRunSummaries(v['runs'])

export const isTrendSeriesResult = (v: unknown): v is TrendSeriesResult =>
  isRecord(v) &&
  typeof v['label'] === 'string' &&
  Array.isArray(v['values']) &&
  v['values'].every(isNumber) &&
  (v['mark'] === undefined || isNumber(v['mark'])) &&
  (v['tone'] === undefined || (typeof v['tone'] === 'string' && trendTones.has(v['tone'])))
