import { isRecord } from '../../lib/record'

export type Outcome = 'pass' | 'fail' | 'skip'

export type LiveTest = { pkg: string; name: string; elapsed_s: number; paused: boolean }

export type TestResult = {
  seq: number
  pkg: string
  name: string
  outcome: Outcome
  duration_s: number
  output: string[]
}

/** Per-test state of one job; `received_at` is the local clock when it arrived, the anchor of the running timers. */
export type JobTests = {
  job_id: number
  seq: number
  runner: string
  done: number
  total: number
  failed: number
  running: LiveTest[]
  running_more: number
  finished: TestResult[]
  dropped: number
  received_at: number
}

/** Contract of `GET /api/run/tests`. */
export type RunTests = { jobs: JobTests[] }

/** Data of a `run.tests` live event. */
export type TestBatch = Omit<JobTests, 'received_at' | 'finished' | 'running'> & {
  running: LiveTest[]
  finished: TestResult[]
}

export type ProfileRow = {
  repo: string
  pkg: string
  name: string
  runs: number
  failed: number
  p50_s: number
  p95_s: number
  mean_s: number
  total_s: number
  cv: number
  latest_s: number
  regression_pct: number
}

export type PackageShare = { repo: string; pkg: string; total_s: number; share: number; tests: number }

/** Contract of `GET /api/tests/profile`. */
export type TestProfile = {
  runs: number
  tests: number
  total_s: number
  slowest: ProfileRow[]
  variable: ProfileRow[]
  regressions: ProfileRow[]
  failing: ProfileRow[]
  packages: PackageShare[]
}

export type HistoryPoint = { run_id: number; attempt: number; duration_s: number; outcome: Outcome; at: string }

const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
const str = (v: unknown): string => (typeof v === 'string' ? v : '')
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : [])

const outcomeOf = (v: unknown): Outcome => (v === 'fail' || v === 'skip' ? v : 'pass')

const readLive = (v: unknown): LiveTest | null =>
  isRecord(v) && str(v['name']) !== ''
    ? { pkg: str(v['pkg']), name: str(v['name']), elapsed_s: num(v['elapsed_s']), paused: v['paused'] === true }
    : null

const readResult = (v: unknown): TestResult | null =>
  isRecord(v) && str(v['pkg']) !== ''
    ? {
        seq: num(v['seq']),
        pkg: str(v['pkg']),
        name: str(v['name']),
        outcome: outcomeOf(v['outcome']),
        duration_s: num(v['duration_s']),
        output: list(v['output']).filter((l): l is string => typeof l === 'string'),
      }
    : null

const keep = <T>(items: unknown[], read: (v: unknown) => T | null): T[] =>
  items.map(read).filter((x): x is T => x !== null)

export const readBatch = (v: unknown): TestBatch | null => {
  if (!isRecord(v) || num(v['job_id']) <= 0) return null
  return {
    job_id: num(v['job_id']),
    seq: num(v['seq']),
    runner: str(v['runner']),
    done: num(v['done']),
    total: num(v['total']),
    failed: num(v['failed']),
    running: keep(list(v['running']), readLive),
    running_more: num(v['running_more']),
    finished: keep(list(v['finished']), readResult),
    dropped: num(v['dropped']),
  }
}

/** Keeps the valid jobs of a `/api/run/tests` body, stamping them with the arrival time. */
export const readRunTests = (body: unknown, at: number = Date.now()): RunTests => ({
  jobs: keep(list(isRecord(body) ? body['jobs'] : []), (j) => {
    const b = readBatch(j)
    return b ? { ...b, received_at: at } : null
  }),
})

const row = (v: unknown): ProfileRow | null =>
  isRecord(v) && str(v['pkg']) !== ''
    ? {
        repo: str(v['repo']),
        pkg: str(v['pkg']),
        name: str(v['name']),
        runs: num(v['runs']),
        failed: num(v['failed']),
        p50_s: num(v['p50_s']),
        p95_s: num(v['p95_s']),
        mean_s: num(v['mean_s']),
        total_s: num(v['total_s']),
        cv: num(v['cv']),
        latest_s: num(v['latest_s']),
        regression_pct: num(v['regression_pct']),
      }
    : null

const share = (v: unknown): PackageShare | null =>
  isRecord(v) && str(v['pkg']) !== ''
    ? { repo: str(v['repo']), pkg: str(v['pkg']), total_s: num(v['total_s']), share: num(v['share']), tests: num(v['tests']) }
    : null

export const readProfile = (body: unknown): TestProfile => {
  const o = isRecord(body) ? body : {}
  return {
    runs: num(o['runs']),
    tests: num(o['tests']),
    total_s: num(o['total_s']),
    slowest: keep(list(o['slowest']), row),
    variable: keep(list(o['variable']), row),
    regressions: keep(list(o['regressions']), row),
    failing: keep(list(o['failing']), row),
    packages: keep(list(o['packages']), share),
  }
}

export const readHistory = (body: unknown): HistoryPoint[] =>
  keep(list(body), (v) =>
    isRecord(v)
      ? {
          run_id: num(v['run_id']),
          attempt: num(v['attempt']),
          duration_s: num(v['duration_s']),
          outcome: outcomeOf(v['outcome']),
          at: str(v['at']),
        }
      : null,
  )
