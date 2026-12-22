import type { ErrorStat, ErrorTest } from '../features/e2e/errorStats'
import { isRecord } from '../lib/record'
import { allNumbers, allTexts, isFramework } from './guards'

/** One test as a tool names it: its title is one text. */
export type E2EErrorTestLine = Omit<ErrorTest, 'title_path'> & { title: string }

/** Errors over a time range; `tests` come only for one error, and then `errors` has that one or none. */
export type E2EErrorsResult = {
  errors: ErrorStat[]
  total: number
  can_read_text: boolean
  tests?: E2EErrorTestLine[]
  tests_total?: number
}

const isSeen = (v: Record<string, unknown>): boolean => {
  const run = v['last_run']
  return (
    allNumbers(v, ['runs']) &&
    allTexts(v, ['id', 'first_at', 'last_at']) &&
    isRecord(run) &&
    allNumbers(run, ['run_id', 'run_attempt']) &&
    allTexts(run, ['sha', 'workflow', 'branch'])
  )
}

const isErrorLine = (v: unknown): v is ErrorStat =>
  isRecord(v) &&
  isSeen(v) &&
  allTexts(v, ['repo', 'message']) &&
  allNumbers(v, ['count', 'tests']) &&
  (v['duration_ms'] === null || allNumbers(v, ['duration_ms'])) &&
  Array.isArray(v['frameworks']) &&
  v['frameworks'].every(isFramework)

const isTestLine = (v: unknown): v is E2EErrorTestLine =>
  isRecord(v) && isSeen(v) && allTexts(v, ['spec', 'project', 'title']) && isFramework(v['framework'])

/** Vets what `list_e2e_errors` answers, with and without the tests of one error. */
export const isE2EErrorsResult = (v: unknown): v is E2EErrorsResult =>
  isRecord(v) &&
  Array.isArray(v['errors']) &&
  v['errors'].every(isErrorLine) &&
  allNumbers(v, ['total']) &&
  typeof v['can_read_text'] === 'boolean' &&
  (v['tests'] === undefined ||
    (Array.isArray(v['tests']) && v['tests'].every(isTestLine) && allNumbers(v, ['tests_total'])))
