import type { Conclusion, Finding, RunSummary, Severity, Status } from '../model/types'
import { isRunSummaries } from '../model/guards'
import { isRecord } from '../lib/record'
import type { Failure, FailureKind } from '../features/diagnosis/types'
import { isFindingGroup } from '../features/insights/types'
import type { FindingGroup } from '../features/insights/types'

export type InsightResult = { groups: FindingGroup[]; analysed?: number }
export type FindingResult = { findings: Finding[] }
export type DiagnosisResult = { run: { repo: string; id: number; attempt: number }; failures: Failure[] }
export type RunSummaryResult = { runs: RunSummary[] }
export type TrendTone = 'neutral' | 'ok' | 'warn' | 'danger'
export type TrendSeriesResult = { label: string; values: number[]; mark?: number; tone?: TrendTone }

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

const isNumberOrNull = (v: unknown): v is number | null => v === null || isNumber(v)

const isFinding = (v: unknown): v is Finding =>
  isRecord(v) &&
  typeof v['id'] === 'string' &&
  typeof v['detector'] === 'string' &&
  typeof v['title'] === 'string' &&
  typeof v['severity'] === 'string' &&
  severities.has(v['severity']) &&
  isRecord(v['savings']) &&
  isNumberOrNull(v['savings']['seconds']) &&
  isNumberOrNull(v['savings']['usd']) &&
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

export type RunRefLike = { repo: string; id: number; attempt: number }
export type AnalysisResult = {
  run?: RunRefLike
  totals: {
    wall_s: number
    runner_s: number
    queue_s: number
    cost_usd?: number | null
    saved_s?: number | null
    saved_usd?: number | null
  }
  coverage?: { skipped?: { id: string; reason: string }[] | null }
  findings: Finding[]
}
export type CompareRow = {
  job: string
  step?: string
  a_s: number | null
  b_s: number | null
  delta_s: number | null
  delta_pct: number | null
}
export type CompareSide = { run: RunRefLike; wall_s: number }
export type CompareResult = { a: CompareSide; b: CompareSide; jobs: CompareRow[]; steps: CompareRow[] }
export type FixPromptResult = { run: RunRefLike; prompt: string }
export type LogHit = {
  t: string
  repo: string
  run_id: number
  attempt: number
  job_id?: number
  level: string
  workflow: string
  job: string
  step: string
  text: string
}
export type LogHitsResult = { lines: LogHit[]; total: number }
export type PrCheck = {
  id: number
  name: string
  app?: string
  status: Status
  conclusion?: Conclusion
  duration_s: number
  run_id?: number
  job_id?: number
  required?: boolean
  annotations_count?: number
}
export type PrChecksResult = {
  pr: { repo: string; number: number; state: string; draft?: boolean; title?: string }
  checks: PrCheck[]
  checks_total?: number
  truncated?: boolean
  title?: string
  author?: string
  branch?: string
  base?: string
}

const isNullableNumber = (v: unknown): v is number | null => v === null || isNumber(v)

const isOptionalNullableNumber = (v: unknown): boolean => v === undefined || isNullableNumber(v)

const isRunRef = (v: unknown): v is RunRefLike =>
  isRecord(v) && typeof v['repo'] === 'string' && isNumber(v['id']) && isNumber(v['attempt'])

const isCompareRow = (v: unknown): v is CompareRow =>
  isRecord(v) &&
  typeof v['job'] === 'string' &&
  (v['step'] === undefined || typeof v['step'] === 'string') &&
  isNullableNumber(v['a_s']) &&
  isNullableNumber(v['b_s']) &&
  isNullableNumber(v['delta_s']) &&
  isNullableNumber(v['delta_pct'])

const isCompareSide = (v: unknown): v is CompareSide =>
  isRecord(v) && isRunRef(v['run']) && isNumber(v['wall_s'])

const isLogHit = (v: unknown): v is LogHit =>
  isRecord(v) &&
  typeof v['t'] === 'string' &&
  typeof v['repo'] === 'string' &&
  isNumber(v['run_id']) &&
  isNumber(v['attempt']) &&
  (v['job_id'] === undefined || isNumber(v['job_id'])) &&
  typeof v['level'] === 'string' &&
  typeof v['workflow'] === 'string' &&
  typeof v['job'] === 'string' &&
  typeof v['step'] === 'string' &&
  typeof v['text'] === 'string'

const statuses: ReadonlySet<string> = new Set<Status>([
  'queued',
  'waiting',
  'in_progress',
  'completed',
  'pending',
])

const conclusions: ReadonlySet<string> = new Set<Conclusion>([
  '',
  'success',
  'failure',
  'cancelled',
  'skipped',
  'timed_out',
  'neutral',
])

const isPrCheck = (v: unknown): v is PrCheck =>
  isRecord(v) &&
  isNumber(v['id']) &&
  typeof v['name'] === 'string' &&
  typeof v['status'] === 'string' &&
  statuses.has(v['status']) &&
  (v['conclusion'] === undefined ||
    (typeof v['conclusion'] === 'string' && conclusions.has(v['conclusion']))) &&
  isNumber(v['duration_s']) &&
  (v['run_id'] === undefined || isNumber(v['run_id'])) &&
  (v['job_id'] === undefined || isNumber(v['job_id']))

export const isAnalysisResult = (v: unknown): v is AnalysisResult =>
  isRecord(v) &&
  isRecord(v['totals']) &&
  isNumber(v['totals']['wall_s']) &&
  isNumber(v['totals']['runner_s']) &&
  isNumber(v['totals']['queue_s']) &&
  isOptionalNullableNumber(v['totals']['saved_s']) &&
  isOptionalNullableNumber(v['totals']['cost_usd']) &&
  Array.isArray(v['findings']) &&
  v['findings'].every(isFinding)

export const isCompareResult = (v: unknown): v is CompareResult =>
  isRecord(v) &&
  isCompareSide(v['a']) &&
  isCompareSide(v['b']) &&
  Array.isArray(v['jobs']) &&
  v['jobs'].every(isCompareRow) &&
  Array.isArray(v['steps']) &&
  v['steps'].every(isCompareRow)

export const isFixPromptResult = (v: unknown): v is FixPromptResult =>
  isRecord(v) && isRunRef(v['run']) && typeof v['prompt'] === 'string'

export const isLogHitsResult = (v: unknown): v is LogHitsResult =>
  isRecord(v) && Array.isArray(v['lines']) && v['lines'].every(isLogHit) && isNumber(v['total'])

export const isPrChecksResult = (v: unknown): v is PrChecksResult =>
  isRecord(v) &&
  isRecord(v['pr']) &&
  typeof v['pr']['repo'] === 'string' &&
  isNumber(v['pr']['number']) &&
  typeof v['pr']['state'] === 'string' &&
  Array.isArray(v['checks']) &&
  v['checks'].every(isPrCheck)
