import { isRecord } from '../../lib/record'
import { pageTime } from '../../lib/now'
import { readSuite, type Suite } from './suite'

export type Outcome = 'pass' | 'fail' | 'skip'

export type LiveTest = { pkg: string; name: string; elapsed_s: number; paused: boolean }

/** One result; in a browser suite a row without a `name` is a whole spec file, and `from_attempt` the earlier attempt that ran it. */
export type TestResult = {
  seq: number
  pkg: string
  name: string
  outcome: Outcome
  duration_s: number
  output: string[]
  at: string
  from_attempt: number
}

/** Per-test state of one job; `t` is the clock of its runner, `received_at` the local clock when the sampler was last heard, the anchor of the running timers. With a `suite` the counters are spec files. */
export type JobTests = {
  job_id: number
  seq: number
  t: number
  runner: string
  done: number
  total: number
  failed: number
  running: LiveTest[]
  running_more: number
  finished: TestResult[]
  dropped: number
  suite: Suite | null
  received_at: number
}

/** Contract of `GET /api/run/tests`: the jobs of one attempt; 0 when the server does not say which. */
export type RunTests = { run_attempt: number; jobs: JobTests[] }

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

/** One run of a test; without a `run_number` the server keeps the run no more, and its workflow, branch and commit are empty. */
export type HistoryPoint = {
  run_id: number
  attempt: number
  run_number: number
  workflow: string
  branch: string
  sha: string
  duration_s: number
  outcome: Outcome
  at: string
}

const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
const str = (v: unknown): string => (typeof v === 'string' ? v : '')
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : [])

const outcomeOf = (v: unknown): Outcome => (v === 'fail' || v === 'skip' ? v : 'pass')

const readLive = (v: unknown): LiveTest | null =>
  isRecord(v) && str(v['name']) !== ''
    ? {
        pkg: str(v['pkg']),
        name: str(v['name']),
        elapsed_s: num(v['elapsed_s']),
        paused: v['paused'] === true,
      }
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
        at: str(v['at']),
        from_attempt: num(v['from_attempt']),
      }
    : null

const keep = <T>(items: unknown[], read: (v: unknown) => T | null): T[] =>
  items.map(read).filter((x): x is T => x !== null)

export const readBatch = (v: unknown): TestBatch | null => {
  if (!isRecord(v) || num(v['job_id']) <= 0) return null
  return {
    job_id: num(v['job_id']),
    seq: num(v['seq']),
    t: Date.parse(str(v['t'])) || 0,
    runner: str(v['runner']),
    done: num(v['done']),
    total: num(v['total']),
    failed: num(v['failed']),
    running: keep(list(v['running']), readLive),
    running_more: num(v['running_more']),
    finished: keep(list(v['finished']), readResult),
    dropped: num(v['dropped']),
    suite: readSuite(v['suite']),
  }
}

/** Keeps the valid jobs of a `/api/run/tests` body, each stamped with the time its sampler was last heard. */
export const readRunTests = (body: unknown, at: number = pageTime()): RunTests => ({
  run_attempt: num(isRecord(body) ? body['run_attempt'] : 0),
  jobs: keep(list(isRecord(body) ? body['jobs'] : []), (j) => {
    const b = readBatch(j)
    return b && isRecord(j) ? { ...b, received_at: at - num(j['silent_s']) * 1000 } : null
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
    ? {
        repo: str(v['repo']),
        pkg: str(v['pkg']),
        total_s: num(v['total_s']),
        share: num(v['share']),
        tests: num(v['tests']),
      }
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
          run_number: num(v['run_number']),
          workflow: str(v['workflow']),
          branch: str(v['branch']),
          sha: str(v['sha']),
          duration_s: num(v['duration_s']),
          outcome: outcomeOf(v['outcome']),
          at: str(v['at']),
        }
      : null,
  )
