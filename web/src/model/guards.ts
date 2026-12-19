import type {
  AppConfig,
  JobStat,
  LiveEvent,
  RunnerStat,
  RunSummary,
  RunView,
  Sample,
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
