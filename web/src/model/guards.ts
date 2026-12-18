import type { AppConfig, LiveEvent, RunSummary, RunView } from './types'

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

export const isLiveEvent = (v: unknown): v is LiveEvent =>
  isRecord(v) && typeof v['type'] === 'string' && typeof v['rev'] === 'number'

export const isRunView = (v: unknown): v is RunView =>
  isRecord(v) && isRecord(v['run']) && typeof v['rev'] === 'number' && isRecord(v['analysis'])

export const isRunSummaries = (v: unknown): v is RunSummary[] =>
  Array.isArray(v) &&
  v.every((r) => isRecord(r) && typeof r['id'] === 'number' && typeof r['repo'] === 'string')

export const isAppConfig = (v: unknown): v is AppConfig =>
  isRecord(v) && (v['mode'] === 'local' || v['mode'] === 'server') && Array.isArray(v['repos'])
