export type LogLevel = 'info' | 'warn' | 'error'

/** One CI log line. Proposed contract of `GET /api/logs?query=&since=&until=&limit=`. */
export type LogLine = {
  t: string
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

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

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
  (v['job_id'] === undefined || typeof v['job_id'] === 'number')

/** Keeps the valid lines of a response body; anything else is dropped. */
export const readLogLines = (body: unknown): LogLine[] => (Array.isArray(body) ? body.filter(isLogLine) : [])
