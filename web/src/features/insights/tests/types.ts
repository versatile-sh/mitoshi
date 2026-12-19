import { isRecord } from '../../../lib/record'

export type TestStat = {
  repo: string
  workflow: string
  suite: string
  name: string
  file?: string
  runs: number
  failed: number
  skipped: number
  flaky: number
  p50_s: number
  p95_s: number
}

export type TestsCoverage = {
  runs_considered: number
  runs_scanned: number
  runs_with_reports: number
  runs_without_reports: number
  runs_failed: number
  cases: number
  truncated: boolean
  globs: string[]
}

/** Contract of `GET /api/tests`. */
export type TestsReport = {
  slowest: TestStat[]
  failing: TestStat[]
  flaky: TestStat[]
  coverage: TestsCoverage
}

const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

const isTestStat = (v: unknown): v is TestStat =>
  isRecord(v) &&
  typeof v['name'] === 'string' &&
  typeof v['suite'] === 'string' &&
  typeof v['repo'] === 'string'

const readStat = (v: TestStat): TestStat => ({
  repo: v.repo,
  workflow: typeof v.workflow === 'string' ? v.workflow : '',
  suite: v.suite,
  name: v.name,
  ...(typeof v.file === 'string' && v.file !== '' ? { file: v.file } : {}),
  runs: num(v.runs),
  failed: num(v.failed),
  skipped: num(v.skipped),
  flaky: num(v.flaky),
  p50_s: num(v.p50_s),
  p95_s: num(v.p95_s),
})

const stats = (v: unknown): TestStat[] => (Array.isArray(v) ? v.filter(isTestStat).map(readStat) : [])

/** Keeps the valid rows of a `/api/tests` body; a body that is not an object reads as an empty report. */
export const readTests = (body: unknown): TestsReport => {
  const o = isRecord(body) ? body : {}
  const c = isRecord(o['coverage']) ? o['coverage'] : {}
  return {
    slowest: stats(o['slowest']),
    failing: stats(o['failing']),
    flaky: stats(o['flaky']),
    coverage: {
      runs_considered: num(c['runs_considered']),
      runs_scanned: num(c['runs_scanned']),
      runs_with_reports: num(c['runs_with_reports']),
      runs_without_reports: num(c['runs_without_reports']),
      runs_failed: num(c['runs_failed']),
      cases: num(c['cases']),
      truncated: c['truncated'] === true,
      globs: Array.isArray(c['globs']) ? c['globs'].filter((g): g is string => typeof g === 'string') : [],
    },
  }
}
