import { isRecord } from '../../lib/record'

export type LogLevel = 'info' | 'warn' | 'error'

/** One CI log line of `GET /api/logs?query=&since=&until=&limit=`; `n` is its number in the log, where the search read the log itself. */
export type LogLine = {
  t: string
  n?: number
  repo: string
  workflow: string
  run_id: number
  attempt: number
  job: string
  job_id?: number
  step: string
  level: LogLevel
  text: string
}

export const levels: LogLevel[] = ['info', 'warn', 'error']

const isLevel = (v: unknown): v is LogLevel => levels.some((l) => l === v)

export const isLogLine = (v: unknown): v is LogLine =>
  isRecord(v) &&
  typeof v['t'] === 'string' &&
  Number.isFinite(Date.parse(v['t'])) &&
  typeof v['repo'] === 'string' &&
  typeof v['workflow'] === 'string' &&
  typeof v['run_id'] === 'number' &&
  typeof v['attempt'] === 'number' &&
  typeof v['job'] === 'string' &&
  typeof v['step'] === 'string' &&
  isLevel(v['level']) &&
  typeof v['text'] === 'string' &&
  (v['n'] === undefined || typeof v['n'] === 'number') &&
  (v['job_id'] === undefined || typeof v['job_id'] === 'number')

/** Keeps the valid lines of a response body; anything else is dropped. */
export const readLogLines = (body: unknown): LogLine[] => (Array.isArray(body) ? body.filter(isLogLine) : [])

export type HistogramBucket = { t: string; count: number; errors: number }

export type FacetCount = { value: string; count: number }

export type LogCoverage = {
  source: string
  runs_scanned: number
  jobs_searched: number
  jobs_not_cached: number
  truncated: boolean
}

/** The answer of `GET /api/logs`: the newest matching lines plus the totals, histogram and facets of every match. */
export type LogSearch = {
  lines: LogLine[]
  total: number
  histogram: HistogramBucket[]
  fields: Record<string, FacetCount[]>
  coverage: LogCoverage | null
}

const isBucket = (v: unknown): v is HistogramBucket =>
  isRecord(v) &&
  typeof v['t'] === 'string' &&
  Number.isFinite(Date.parse(v['t'])) &&
  typeof v['count'] === 'number' &&
  typeof v['errors'] === 'number'

const isFacet = (v: unknown): v is FacetCount =>
  isRecord(v) && typeof v['value'] === 'string' && typeof v['count'] === 'number'

const readFields = (v: unknown): Record<string, FacetCount[]> =>
  isRecord(v)
    ? Object.fromEntries(
        Object.entries(v).map(([k, list]) => [k, Array.isArray(list) ? list.filter(isFacet) : []]),
      )
    : {}

const readCoverage = (v: unknown): LogCoverage | null => {
  if (!isRecord(v)) return null
  const n = (k: string): number => (typeof v[k] === 'number' ? v[k] : 0)
  return {
    source: typeof v['source'] === 'string' ? v['source'] : '',
    runs_scanned: n('runs_scanned'),
    jobs_searched: n('jobs_searched'),
    jobs_not_cached: n('jobs_not_cached'),
    truncated: v['truncated'] === true,
  }
}

/** Reads a `/api/logs` body; a bare array of lines (the demo fixture) has no totals, histogram or facets. */
export const readLogSearch = (body: unknown): LogSearch => {
  if (Array.isArray(body)) {
    const lines = readLogLines(body)
    return { lines, total: lines.length, histogram: [], fields: {}, coverage: null }
  }
  const o = isRecord(body) ? body : {}
  const lines = readLogLines(o['lines'])
  return {
    lines,
    total: typeof o['total'] === 'number' ? o['total'] : lines.length,
    histogram: Array.isArray(o['histogram']) ? o['histogram'].filter(isBucket) : [],
    fields: readFields(o['fields']),
    coverage: readCoverage(o['coverage']),
  }
}

export type NumberedLine = { n: number; text: string }

/** The answer of `GET /api/logs/around`: some lines of a job log in their order, and the numbers of the ones written at the moment asked for. */
export type LinesAround = { from: number; to: number; lines: NumberedLine[] }

const isNumbered = (v: unknown): v is NumberedLine =>
  isRecord(v) && typeof v['n'] === 'number' && typeof v['text'] === 'string'

export const readAround = (body: unknown): LinesAround => {
  const o = isRecord(body) ? body : {}
  const n = (k: string): number => (typeof o[k] === 'number' ? o[k] : 0)
  return {
    from: n('from'),
    to: n('to'),
    lines: Array.isArray(o['lines']) ? o['lines'].filter(isNumbered) : [],
  }
}
