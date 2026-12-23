import { isRecord } from '../../lib/record'
import { readSkipped, type SkippedReports } from '../../model/skipped'

/** A test somebody set aside: its failures count for nothing until `until`, or for good without it; `expired` says that the end passed. */
export type Quarantine = {
  repo: string
  suite: string
  name: string
  file?: string
  stack?: string
  reason?: string
  actor: string
  at: string
  until?: string
  expired?: boolean
}

export type FlakyTest = {
  repo: string
  workflow: string
  suite: string
  name: string
  project?: string
  file?: string
  runs: number
  shas: number
  flips: number
  flip_rate: number
  last_seen: string
  last_flip: string
  quarantined: boolean
  quarantine?: Quarantine
}

export type FlakyCoverage = {
  runs_considered: number
  runs_scanned: number
  runs_with_reports: number
  runs_without_reports: number
  runs_failed: number
  skipped: SkippedReports[]
  truncated: boolean
  pending?: number
  globs: string[]
}

/** Contract of `GET /api/flaky`. */
export type FlakyReport = {
  tests: FlakyTest[]
  quarantined: FlakyTest[]
  coverage: FlakyCoverage
}

export type TestOutcome = 'passed' | 'failed' | 'error' | 'skipped'

export type Observation = {
  run_id: number
  attempt: number
  run_number: number
  project?: string
  sha: string
  workflow: string
  branch: string
  at: string
  status: TestOutcome
  flip: boolean
  retried?: boolean
}

/** Contract of `GET /api/flaky/history`. */
export type FlakyHistory = {
  repo: string
  suite: string
  name: string
  observations: Observation[]
  quarantine?: Quarantine
}

const outcomes: readonly TestOutcome[] = ['passed', 'failed', 'error', 'skipped']

const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
const str = (v: unknown): string => (typeof v === 'string' ? v : '')

/** Reads a quarantine; a body without the name of a test is none. */
export const readQuarantine = (v: unknown): Quarantine | undefined => {
  if (!isRecord(v) || str(v['name']) === '') return undefined
  const file = str(v['file'])
  const stack = str(v['stack'])
  const reason = str(v['reason'])
  const until = str(v['until'])
  return {
    repo: str(v['repo']),
    suite: str(v['suite']),
    name: str(v['name']),
    ...(file ? { file } : {}),
    ...(stack ? { stack } : {}),
    ...(reason ? { reason } : {}),
    actor: str(v['actor']),
    at: str(v['at']),
    ...(until ? { until } : {}),
    ...(v['expired'] === true ? { expired: true } : {}),
  }
}

const readTest = (v: unknown): FlakyTest | null => {
  if (!isRecord(v) || str(v['name']) === '' || str(v['repo']) === '') return null
  const file = str(v['file'])
  const project = str(v['project'])
  const quarantine = readQuarantine(v['quarantine'])
  return {
    repo: str(v['repo']),
    workflow: str(v['workflow']),
    suite: str(v['suite']),
    name: str(v['name']),
    ...(project ? { project } : {}),
    ...(file ? { file } : {}),
    runs: num(v['runs']),
    shas: num(v['shas']),
    flips: num(v['flips']),
    flip_rate: num(v['flip_rate']),
    last_seen: str(v['last_seen']),
    last_flip: str(v['last_flip']),
    quarantined: v['quarantined'] === true,
    ...(quarantine ? { quarantine } : {}),
  }
}

const tests = (v: unknown): FlakyTest[] =>
  Array.isArray(v) ? v.map(readTest).filter((t): t is FlakyTest => t !== null) : []

/** Keeps the valid rows of a `/api/flaky` body; a body that is not an object reads as an empty report. */
export const readFlaky = (body: unknown): FlakyReport => {
  const o = isRecord(body) ? body : {}
  const c = isRecord(o['coverage']) ? o['coverage'] : {}
  return {
    tests: tests(o['tests']),
    quarantined: tests(o['quarantined']),
    coverage: {
      runs_considered: num(c['runs_considered']),
      runs_scanned: num(c['runs_scanned']),
      runs_with_reports: num(c['runs_with_reports']),
      runs_without_reports: num(c['runs_without_reports']),
      runs_failed: num(c['runs_failed']),
      skipped: readSkipped(c['skipped']),
      truncated: c['truncated'] === true,
      pending: num(c['pending']),
      globs: Array.isArray(c['globs']) ? c['globs'].filter((g): g is string => typeof g === 'string') : [],
    },
  }
}

const readObservation = (v: unknown): Observation | null => {
  if (!isRecord(v)) return null
  const status = outcomes.find((o) => o === v['status'])
  if (!status) return null
  const project = str(v['project'])
  return {
    run_id: num(v['run_id']),
    attempt: num(v['attempt']),
    run_number: num(v['run_number']),
    ...(project ? { project } : {}),
    sha: str(v['sha']),
    workflow: str(v['workflow']),
    branch: str(v['branch']),
    at: str(v['at']),
    status,
    flip: v['flip'] === true,
    ...(v['retried'] === true ? { retried: true } : {}),
  }
}

/** Keeps the valid observations of a `/api/flaky/history` body, newest first as the server sends them. */
export const readFlakyHistory = (body: unknown): FlakyHistory => {
  const o = isRecord(body) ? body : {}
  const quarantine = readQuarantine(o['quarantine'])
  return {
    repo: str(o['repo']),
    suite: str(o['suite']),
    name: str(o['name']),
    observations: Array.isArray(o['observations'])
      ? o['observations'].map(readObservation).filter((x): x is Observation => x !== null)
      : [],
    ...(quarantine ? { quarantine } : {}),
  }
}
