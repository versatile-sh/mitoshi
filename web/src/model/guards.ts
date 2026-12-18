import type { AppConfig, LiveEvent, RunSummary, RunView, Sample, TrendPoint } from './types'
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

export const isAppConfig = (v: unknown): v is AppConfig =>
  isRecord(v) && (v['mode'] === 'local' || v['mode'] === 'server') && Array.isArray(v['repos'])
