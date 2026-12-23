import { isPlainRecord } from '../../lib/record'
import { freshness, list, num, numOrNull, str, texts, type Json } from '../../model/read'
import type {
  Annotation,
  AnnotationLevel,
  DeliveryIssue,
  DeliveryKind,
  Diagnosis,
  Failure,
  FailureKind,
} from './types'

const kinds: readonly FailureKind[] = [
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
]

const levels: readonly AnnotationLevel[] = ['failure', 'warning', 'notice']

const deliveries: readonly DeliveryKind[] = [
  'webhook_failed',
  'webhook_missing',
  'runner_offline',
  'queued_too_long',
  'rate_limited',
]

const kindOf = (v: unknown): FailureKind => kinds.find((k) => k === v) ?? 'unknown'

const ids = (v: unknown): number[] =>
  Array.isArray(v) ? v.filter((x): x is number => typeof x === 'number' && Number.isSafeInteger(x)) : []

const readFailure = (r: Json): Failure | null => {
  const id = str(r['id'])
  const jobId = numOrNull(r['job_id'])
  if (!id || jobId === null) return null
  const kind = kindOf(r['kind'])
  const jobIds = ids(r['job_ids'])
  const upstream = texts(r['upstream'])
  const count = num(r['count'])
  const stepNumber = num(r['step_number'])
  const line = num(r['line'])
  const logLine = num(r['log_line'])
  const firstSeen = num(r['first_seen_run'])
  return {
    id,
    job_id: jobId,
    ...(jobIds.length ? { job_ids: jobIds } : {}),
    ...(count > 0 ? { count } : {}),
    ...(upstream.length ? { upstream } : {}),
    ...(stepNumber > 0 ? { step_number: stepNumber } : {}),
    kind,
    gate: kind === 'gate',
    ...(str(r['tool']) ? { tool: str(r['tool']) } : {}),
    ...(str(r['rule']) ? { rule: str(r['rule']) } : {}),
    title: str(r['title']),
    ...(str(r['test']) ? { test: str(r['test']) } : {}),
    ...(str(r['file']) ? { file: str(r['file']) } : {}),
    ...(line > 0 ? { line } : {}),
    message: str(r['message']),
    excerpt: Array.isArray(r['excerpt']) ? texts(r['excerpt']) : null,
    ...(logLine > 0 ? { log_line: logLine } : {}),
    ...(firstSeen > 0 ? { first_seen_run: firstSeen } : {}),
    ...(r['flaky'] === true ? { flaky: true } : {}),
    ...(r['quarantined'] === true ? { quarantined: true } : {}),
    hint: str(r['hint']),
  }
}

const readAnnotation = (r: Json): Annotation | null => {
  const jobId = numOrNull(r['job_id'])
  const level = levels.find((l) => l === r['level'])
  if (jobId === null || !level) return null
  return {
    job_id: jobId,
    level,
    ...(str(r['path']) ? { path: str(r['path']) } : {}),
    ...(num(r['start_line']) > 0 ? { start_line: num(r['start_line']) } : {}),
    ...(num(r['end_line']) > 0 ? { end_line: num(r['end_line']) } : {}),
    ...(str(r['title']) ? { title: str(r['title']) } : {}),
    message: str(r['message']),
    ...(str(r['url']) ? { url: str(r['url']) } : {}),
  }
}

const readDelivery = (r: Json): DeliveryIssue | null => {
  const kind = deliveries.find((d) => d === r['kind'])
  if (!kind) return null
  return {
    kind,
    detail: str(r['detail']),
    at: str(r['at']),
    ...(str(r['delivery_id']) ? { delivery_id: str(r['delivery_id']) } : {}),
  }
}

const present = <T>(items: (T | null)[]): T[] => items.filter((x): x is T => x !== null)

/** Reads the `run/diagnosis` body defensively, keeping `gate`, `job_ids`, `count` and `upstream` of every failure. */
export const readDiagnosis = (raw: unknown): Diagnosis => {
  if (!isPlainRecord(raw)) return { failures: null, annotations: null, delivery: null }
  return {
    ...freshness(raw),
    failures: Array.isArray(raw['failures']) ? present(list(raw['failures']).map(readFailure)) : null,
    annotations: Array.isArray(raw['annotations'])
      ? present(list(raw['annotations']).map(readAnnotation))
      : null,
    delivery: Array.isArray(raw['delivery']) ? present(list(raw['delivery']).map(readDelivery)) : null,
  }
}
