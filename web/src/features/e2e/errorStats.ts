import { asRecord, list, num, numOrNull, str, texts, type Json } from '../../model/read'
import { coverage, framework } from './read'
import type { Coverage, Framework, PastResult } from './types'

/** The run an error was last seen in. */
export type ErrorRun = Pick<
  PastResult,
  'run_id' | 'run_attempt' | 'run_number' | 'workflow' | 'branch' | 'sha'
>

type Seen = { runs: number; first_at: string; last_at: string; last_run: ErrorRun }

/** One error over a time range: `count` is failed attempts, `message` is empty for a reader who may not see it, and `duration_ms` null when no report has times. */
export type ErrorStat = Seen & {
  repo: string
  id: string
  frameworks: Framework[]
  message: string
  count: number
  tests: number
  duration_ms: number | null
}

/** One test that had an error; `title_path` is empty when only its id is known. */
export type ErrorTest = Seen & {
  id: string
  spec: string
  project: string
  title_path: string[]
  framework: Framework
}

export type E2EErrors = {
  errors: ErrorStat[]
  total: number
  failures: number
  can_read_text: boolean
  coverage: Coverage
  next: string
}

/** The tests that had one error; `error` is null when no run of the range had it. */
export type E2EErrorTests = {
  error: ErrorStat | null
  tests: ErrorTest[]
  total: number
  coverage: Coverage
  next: string
}

const seen = (o: Json): Seen => {
  const run = asRecord(o['last_run'])
  return {
    runs: num(o['runs']),
    first_at: str(o['first_at']),
    last_at: str(o['last_at']),
    last_run: {
      run_id: num(run['run_id']),
      run_attempt: num(run['run_attempt']),
      run_number: num(run['run_number']),
      workflow: str(run['workflow']),
      branch: str(run['branch']),
      sha: str(run['sha']),
    },
  }
}

const errorStat = (o: Json): ErrorStat => ({
  ...seen(o),
  repo: str(o['repo']),
  id: str(o['id']),
  frameworks: texts(o['frameworks']).map(framework),
  message: str(o['message']),
  count: num(o['count']),
  tests: num(o['tests']),
  duration_ms: numOrNull(o['duration_ms']),
})

const errorTest = (o: Json): ErrorTest => ({
  ...seen(o),
  id: str(o['id']),
  spec: str(o['spec']),
  project: str(o['project']),
  title_path: texts(o['title_path']),
  framework: framework(o['framework']),
})

/** Reads the errors of a time range. */
export const readErrors = (body: unknown): E2EErrors => {
  const o = asRecord(body)
  return {
    errors: list(o['errors']).map(errorStat),
    total: num(o['total']),
    failures: num(o['failures']),
    can_read_text: o['can_read_text'] === true,
    coverage: coverage(o['coverage']),
    next: str(o['next']),
  }
}

/** Reads the tests that had one error. */
export const readErrorTests = (body: unknown): E2EErrorTests => {
  const o = asRecord(body)
  return {
    error: o['error'] ? errorStat(asRecord(o['error'])) : null,
    tests: list(o['tests']).map(errorTest),
    total: num(o['total']),
    coverage: coverage(o['coverage']),
    next: str(o['next']),
  }
}
