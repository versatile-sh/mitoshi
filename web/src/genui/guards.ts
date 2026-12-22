import type { Conclusion, Finding, RunSummary, Severity, Status } from '../model/types'
import { isRunSummaries } from '../model/guards'
import { isRecord } from '../lib/record'
import type { Failure, FailureKind } from '../features/diagnosis/types'
import { isFindingGroup } from '../features/insights/types'
import type { FindingGroup } from '../features/insights/types'
import {
  attemptStatuses,
  outcomes,
  type AttemptStatus,
  type Framework,
  type Outcome,
  type Shards,
  type Totals,
} from '../features/e2e/types'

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

type E2ENamed = { id: string; spec: string; project: string; title: string }
export type E2ETestLine = E2ENamed & {
  outcome: Outcome
  duration_ms: number | null
  retries: number | null
}
export type E2ERunLine = {
  repo: string
  run_id: number
  run_attempt: number
  framework: Framework
  totals: Totals
  workflow: string
  branch: string
  projects: string
}
export type E2ERunsResult = {
  runs: E2ERunLine[]
  total: number
  pass_rate: number | null
  flaky_rate: number | null
  p50_ms: number | null
}
export type E2EToolLine = {
  framework: Framework
  limited: boolean
  duration_ms: number | null
  totals: Totals
  shards: Shards | null
  carried?: unknown
  tests: E2ETestLine[]
  matched: number
}
const liveStates = ['running', 'no_result_yet', 'between_specs', 'silent', 'ended', 'reported'] as const
export type E2ELiveState = (typeof liveStates)[number]
export type E2ELiveSuite = {
  job_id: number
  shard?: number
  shards?: number
  state: E2ELiveState
  specs: { done: number; total: number | null; not_run: number }
  tests: Totals
  running?: string
}
export type E2ELiveTest = {
  outcome: Outcome
  whole_spec?: boolean
  duration_ms: number | null
  spec: string
  project: string
  title: string
}
export type E2ELive = {
  suites: E2ELiveSuite[]
  suites_more?: number
  tests: E2ELiveTest[] | null
  truncated: boolean
}
export type E2ERunResult = {
  repo: string
  run_id: number
  run_attempt: number
  runs: E2EToolLine[]
  in_progress?: boolean
  live?: E2ELive
}
export type E2EAttemptLine = {
  retry: number
  status: AttemptStatus
  duration_ms: number | null
  media: Record<string, number>
  error?: string
  steps?: string
}
export type E2ETestResult = {
  framework?: Framework
  test: E2ETestLine
  attempts: E2EAttemptLine[]
  attempts_total: number
}
export type E2EStatLine = E2ENamed & {
  runs: number
  failed: number
  flaky: number | null
  p50_ms: number | null
}
export type E2EPastLine = {
  run_id: number
  run_attempt: number
  sha: string
  at: string
  outcome: Outcome
  duration_ms: number | null
  retries: number | null
}
export type E2EHistoryResult = {
  repo: string
  test: E2EStatLine
  results: E2EPastLine[]
  first_failing: E2EPastLine | null
  projects: E2EStatLine[]
}

/** Whether each of these keys holds a finite number. */
export const allNumbers = (o: Record<string, unknown>, keys: readonly string[]): boolean =>
  keys.every((k) => isNumber(o[k]))

/** Whether each of these keys holds a text. */
export const allTexts = (o: Record<string, unknown>, keys: readonly string[]): boolean =>
  keys.every((k) => typeof o[k] === 'string')

/** Whether a value names a tool; one the pages do not know is shown by its id. */
export const isFramework = (v: unknown): v is Framework => typeof v === 'string' && v !== ''

const isOutcome = (v: unknown): v is Outcome => outcomes.some((o) => o === v)

/** Whether a value has the counts of a suite. */
export const isTotals = (v: unknown): v is Totals =>
  isRecord(v) &&
  allNumbers(v, ['tests', 'passed', 'failed', 'skipped']) &&
  isNullableNumber(v['flaky']) &&
  isNullableNumber(v['not_run'])

const areNumbers = (v: unknown): v is number[] => Array.isArray(v) && v.every(isNumber)

const isShards = (v: unknown): v is Shards =>
  isRecord(v) && isNumber(v['total']) && areNumbers(v['reported']) && areNumbers(v['missing'])

const isE2ENamed = (v: Record<string, unknown>): boolean => allTexts(v, ['id', 'spec', 'project', 'title'])

const isE2ETestLine = (v: unknown): v is E2ETestLine =>
  isRecord(v) &&
  isE2ENamed(v) &&
  isOutcome(v['outcome']) &&
  isNullableNumber(v['duration_ms']) &&
  isNullableNumber(v['retries'])

const isE2ERunLine = (v: unknown): v is E2ERunLine =>
  isRecord(v) &&
  allTexts(v, ['repo', 'workflow', 'branch', 'projects']) &&
  allNumbers(v, ['run_id', 'run_attempt']) &&
  isFramework(v['framework']) &&
  isTotals(v['totals'])

export const isE2ERunsResult = (v: unknown): v is E2ERunsResult =>
  isRecord(v) &&
  Array.isArray(v['runs']) &&
  v['runs'].every(isE2ERunLine) &&
  isNumber(v['total']) &&
  isNullableNumber(v['pass_rate']) &&
  isNullableNumber(v['flaky_rate']) &&
  isNullableNumber(v['p50_ms'])

const isE2EToolLine = (v: unknown): v is E2EToolLine =>
  isRecord(v) &&
  isFramework(v['framework']) &&
  typeof v['limited'] === 'boolean' &&
  isNullableNumber(v['duration_ms']) &&
  isTotals(v['totals']) &&
  (v['shards'] === null || isShards(v['shards'])) &&
  Array.isArray(v['tests']) &&
  v['tests'].every(isE2ETestLine) &&
  isNumber(v['matched'])

const isOptional = <T>(v: unknown, is: (v: unknown) => v is T): v is T | undefined => v === undefined || is(v)

const isText = (v: unknown): v is string => typeof v === 'string'

const isFlag = (v: unknown): v is boolean => typeof v === 'boolean'

const isE2ELiveSuite = (v: unknown): v is E2ELiveSuite =>
  isRecord(v) &&
  isNumber(v['job_id']) &&
  isOptional(v['shard'], isNumber) &&
  isOptional(v['shards'], isNumber) &&
  liveStates.some((s) => s === v['state']) &&
  isRecord(v['specs']) &&
  allNumbers(v['specs'], ['done', 'not_run']) &&
  isNullableNumber(v['specs']['total']) &&
  isTotals(v['tests']) &&
  isOptional(v['running'], isText)

const isE2ELiveTest = (v: unknown): v is E2ELiveTest =>
  isRecord(v) &&
  allTexts(v, ['spec', 'project', 'title']) &&
  isOutcome(v['outcome']) &&
  isOptional(v['whole_spec'], isFlag) &&
  isNullableNumber(v['duration_ms'])

const isE2ELive = (v: unknown): v is E2ELive =>
  isRecord(v) &&
  Array.isArray(v['suites']) &&
  v['suites'].every(isE2ELiveSuite) &&
  isOptional(v['suites_more'], isNumber) &&
  (v['tests'] === null || (Array.isArray(v['tests']) && v['tests'].every(isE2ELiveTest))) &&
  isFlag(v['truncated'])

export const isE2ERunResult = (v: unknown): v is E2ERunResult =>
  isRecord(v) &&
  typeof v['repo'] === 'string' &&
  allNumbers(v, ['run_id', 'run_attempt']) &&
  Array.isArray(v['runs']) &&
  v['runs'].every(isE2EToolLine) &&
  isOptional(v['in_progress'], isFlag) &&
  isOptional(v['live'], isE2ELive)

const isE2EAttemptLine = (v: unknown): v is E2EAttemptLine =>
  isRecord(v) &&
  isNumber(v['retry']) &&
  attemptStatuses.some((s) => s === v['status']) &&
  isNullableNumber(v['duration_ms']) &&
  isRecord(v['media']) &&
  Object.values(v['media']).every(isNumber) &&
  (v['error'] === undefined || typeof v['error'] === 'string') &&
  (v['steps'] === undefined || typeof v['steps'] === 'string')

export const isE2ETestResult = (v: unknown): v is E2ETestResult =>
  isRecord(v) &&
  isE2ETestLine(v['test']) &&
  Array.isArray(v['attempts']) &&
  v['attempts'].every(isE2EAttemptLine) &&
  isNumber(v['attempts_total'])

const isE2EStatLine = (v: unknown): v is E2EStatLine =>
  isRecord(v) &&
  isE2ENamed(v) &&
  allNumbers(v, ['runs', 'failed']) &&
  isNullableNumber(v['flaky']) &&
  isNullableNumber(v['p50_ms'])

const isE2EPastLine = (v: unknown): v is E2EPastLine =>
  isRecord(v) &&
  allNumbers(v, ['run_id', 'run_attempt']) &&
  allTexts(v, ['sha', 'at']) &&
  isOutcome(v['outcome']) &&
  isNullableNumber(v['duration_ms']) &&
  isNullableNumber(v['retries'])

export const isE2EHistoryResult = (v: unknown): v is E2EHistoryResult =>
  isRecord(v) &&
  typeof v['repo'] === 'string' &&
  isE2EStatLine(v['test']) &&
  Array.isArray(v['results']) &&
  v['results'].every(isE2EPastLine) &&
  (v['first_failing'] === null || isE2EPastLine(v['first_failing'])) &&
  Array.isArray(v['projects']) &&
  v['projects'].every(isE2EStatLine)
