import { isRecord } from '../../lib/record'
import type { Conclusion, Status } from '../../model/types'
import type { Follow, Follows, FollowSink } from './types'

const STATUSES: readonly Status[] = ['queued', 'waiting', 'in_progress', 'completed', 'pending']
const CONCLUSIONS: readonly Conclusion[] = [
  'success',
  'failure',
  'cancelled',
  'skipped',
  'timed_out',
  'neutral',
  'action_required',
  'startup_failure',
  'stale',
]

const text = (v: unknown): string => (typeof v === 'string' ? v : '')
const count = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : 0)
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : [])

/** A followed run as the server sends it, or null when it does not say which run it is. */
export const readFollow = (v: unknown): Follow | null => {
  if (!isRecord(v)) return null
  const repo = text(v['repo'])
  const id = count(v['id'])
  if (repo === '' || id === 0) return null
  return {
    repo,
    id,
    attempt: count(v['attempt']) || 1,
    number: count(v['number']),
    workflow: text(v['workflow']),
    title: text(v['title']),
    branch: text(v['branch']),
    status: STATUSES.find((s) => s === v['status']) ?? 'queued',
    conclusion: CONCLUSIONS.find((c) => c === v['conclusion']) ?? '',
    startedAt: text(v['started_at']),
    endedAt: text(v['ended_at']),
    jobsDone: count(v['jobs_done']),
    jobsTotal: count(v['jobs_total']),
    jobsFailed: count(v['jobs_failed']),
    expectedS: count(v['expected_s']),
    sinks: list(v['sinks']).map(text).filter(Boolean),
    note: text(v['note']),
  }
}

const readSink = (v: unknown): FollowSink | null =>
  isRecord(v) && text(v['name']) !== '' ? { name: text(v['name']), kind: text(v['kind']) } : null

export const readFollows = (body: unknown): Follows => {
  const v = isRecord(body) ? body : {}
  return {
    limit: count(v['limit']) || 20,
    sinks: list(v['sinks']).flatMap((s) => readSink(s) ?? []),
    follows: list(v['follows']).flatMap((f) => readFollow(f) ?? []),
  }
}
