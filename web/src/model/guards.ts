import type {
  AppConfig,
  JobStat,
  LiveEvent,
  RunnerStat,
  RepoSync,
  RunSummary,
  RunView,
  Sample,
  QueueReport,
  StatsReport,
  TrendPoint,
} from './types'
import { isRecord } from '../lib/record'

export const isLiveEvent = (v: unknown): v is LiveEvent =>
  isRecord(v) && typeof v['type'] === 'string' && typeof v['rev'] === 'number'

const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)

const isNullableArray = (v: unknown): boolean => v === null || v === undefined || Array.isArray(v)

export const isRunView = (v: unknown): v is RunView => {
  if (!isRecord(v) || !isRecord(v['run']) || !isRecord(v['analysis'])) return false
  const totals = v['analysis']['totals']
  return (
    isNumber(v['rev']) &&
    typeof v['at'] === 'string' &&
    isNumber(v['elapsed_s']) &&
    isNumber(v['eta_s']) &&
    typeof v['has_samples'] === 'boolean' &&
    isNullableArray(v['jobs']) &&
    isNullableArray(v['shards']) &&
    isRecord(totals) &&
    isNumber(totals['wall_s']) &&
    isNumber(totals['runner_s']) &&
    isNumber(totals['queue_s'])
  )
}

export const isRunSummary = (v: unknown): v is RunSummary =>
  isRecord(v) &&
  isNumber(v['id']) &&
  typeof v['repo'] === 'string' &&
  typeof v['workflow'] === 'string' &&
  typeof v['status'] === 'string' &&
  typeof v['created_at'] === 'string' &&
  isNumber(v['duration_s']) &&
  isNumber(v['jobs_done']) &&
  isNumber(v['jobs_total']) &&
  isNumber(v['findings'])

export const isRunSummaries = (v: unknown): v is RunSummary[] => Array.isArray(v) && v.every(isRunSummary)

export const isRepoSyncs = (v: unknown): v is RepoSync[] =>
  Array.isArray(v) &&
  v.every(
    (r) =>
      isRecord(r) &&
      typeof r['repo'] === 'string' &&
      typeof r['syncing'] === 'boolean' &&
      isNumber(r['stored']) &&
      (r['synced_at'] === null || typeof r['synced_at'] === 'string'),
  )

export const isSamples = (v: unknown): v is Sample[] => v === null || Array.isArray(v)

export const isTrendPoints = (v: unknown): v is TrendPoint[] =>
  Array.isArray(v) &&
  v.every(
    (p) =>
      isRecord(p) &&
      isNumber(p['run_id']) &&
      typeof p['created_at'] === 'string' &&
      isNumber(p['duration_s']) &&
      typeof p['conclusion'] === 'string',
  )

const isExportsConfig = (v: unknown): boolean =>
  v === undefined ||
  (isRecord(v) &&
    (v['since'] === undefined || typeof v['since'] === 'string') &&
    (v['observed'] === undefined || isNumber(v['observed'])) &&
    (v['grafana_url'] === undefined || typeof v['grafana_url'] === 'string'))

export const isAppConfig = (v: unknown): v is AppConfig =>
  isRecord(v) &&
  (v['mode'] === 'local' || v['mode'] === 'server') &&
  Array.isArray(v['repos']) &&
  isExportsConfig(v['exports'])

const isJobStat = (v: unknown): v is JobStat =>
  isRecord(v) &&
  typeof v['repo'] === 'string' &&
  typeof v['workflow'] === 'string' &&
  typeof v['job'] === 'string' &&
  isNumber(v['runs']) &&
  isNumber(v['failed']) &&
  isNumber(v['cancelled']) &&
  isNumber(v['p50_s']) &&
  isNumber(v['p95_s']) &&
  isNumber(v['queue_p50_s']) &&
  isNumber(v['billed_min'])

const isRunnerStat = (v: unknown): v is RunnerStat =>
  isRecord(v) &&
  typeof v['runner'] === 'string' &&
  typeof v['os'] === 'string' &&
  isNumber(v['jobs']) &&
  isNumber(v['runner_s']) &&
  isNumber(v['billed_min']) &&
  (v['cost_usd'] === null || isNumber(v['cost_usd'])) &&
  isNumber(v['queue_p50_s'])

export const isStatsReport = (v: unknown): v is StatsReport => {
  if (!isRecord(v) || !isRecord(v['coverage'])) return false
  const cov = v['coverage']
  return (
    Array.isArray(v['jobs']) &&
    v['jobs'].every(isJobStat) &&
    Array.isArray(v['runners']) &&
    v['runners'].every(isRunnerStat) &&
    isNumber(cov['runs_considered']) &&
    isNumber(cov['runs_analysed']) &&
    isNumber(cov['runs_failed']) &&
    typeof cov['truncated'] === 'boolean'
  )
}

const QUEUE_KINDS = new Set(['github-hosted', 'larger', 'self-hosted', 'arc'])

const isNullableNumber = (v: unknown): boolean => v === null || isNumber(v)

const isNumbers = (v: unknown): boolean => Array.isArray(v) && v.every(isNumber)

const isQueueGroup = (v: unknown): boolean =>
  isRecord(v) &&
  typeof v['label'] === 'string' &&
  QUEUE_KINDS.has(String(v['kind'])) &&
  isNumber(v['jobs']) &&
  isNumber(v['wait_p50_s']) &&
  isNumber(v['wait_p95_s']) &&
  isNumber(v['wait_max_s']) &&
  isNumber(v['exec_p50_s']) &&
  isNumber(v['exec_p95_s'])

const isQueueRepo = (v: unknown): boolean =>
  isRecord(v) &&
  typeof v['repo'] === 'string' &&
  isNumber(v['jobs']) &&
  isNumber(v['wait_p50_s']) &&
  isNumber(v['wait_p95_s']) &&
  isNumber(v['wait_max_s'])

const isSaturationSeries = (v: unknown): boolean =>
  isRecord(v) &&
  typeof v['label'] === 'string' &&
  QUEUE_KINDS.has(String(v['kind'])) &&
  isNumber(v['peak_running']) &&
  isNumber(v['peak_waiting']) &&
  isNumbers(v['running']) &&
  isNumbers(v['waiting']) &&
  isNullableNumber(v['runners_online']) &&
  isNullableNumber(v['runners_busy'])

const isReadState = (v: unknown): boolean =>
  isRecord(v) && [v['repositories'], v['read'], v['pending'], v['unavailable'], v['skipped']].every(isNumber)

export const isQueueReport = (v: unknown): v is QueueReport => {
  if (!isRecord(v) || !isRecord(v['coverage']) || !isRecord(v['saturation']) || !isRecord(v['skipped']))
    return false
  const sat = v['saturation']
  const cov = v['coverage']
  return (
    Array.isArray(v['labels']) &&
    v['labels'].every(isQueueGroup) &&
    Array.isArray(v['repos']) &&
    v['repos'].every(isQueueRepo) &&
    Array.isArray(sat['series']) &&
    sat['series'].every(isSaturationSeries) &&
    isNumber(sat['bucket_s']) &&
    isNullableNumber(sat['runners_online']) &&
    isRecord(v['runners']) &&
    isNumber(v['runners']['read']) &&
    isNumber(v['runners']['unavailable']) &&
    isNumber(v['skipped']['unstarted']) &&
    isNumber(v['skipped']['invalid']) &&
    isReadState(v['reads']) &&
    isNumber(cov['runs_considered']) &&
    isNumber(cov['runs_analysed']) &&
    isNumber(cov['runs_failed']) &&
    typeof cov['truncated'] === 'boolean'
  )
}
