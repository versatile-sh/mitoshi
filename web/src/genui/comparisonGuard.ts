import type { Framework, Totals } from '../features/e2e/types'
import { isRecord } from '../lib/record'
import { allNumbers, allTexts, isFramework, isTotals } from './guards'

/** How many tests a list has, `null` when nobody can know it. */
export type E2ECount = { count: number; partial?: boolean } | null

/** One test of a list, as the tool names it: its title is one text. */
export type E2EComparedLine = { list: string; id: string; spec: string; project: string; title: string }

/** What a run did to the tests of one tool; the tests of all lists come in one array. */
export type E2EComparedTool = {
  framework: Framework
  base: Record<string, unknown> | null
  gaps: string[]
  totals: Totals | null
  failed: Record<'new' | 'known' | 'unknown' | 'fixed', E2ECount>
  flaky: Record<'new' | 'known' | 'unknown' | 'gone', E2ECount>
  added: E2ECount
  removed: E2ECount
  changed: E2ECount
  tests: E2EComparedLine[]
  matched: number
}

/** One run with each of its tools against the base. */
export type E2EComparedRun = {
  run_id: number
  run_attempt: number
  running: boolean
  workflow: string
  base_branch: string
  tools: E2EComparedTool[]
}

/** The comparison of one run, or of the runs of a pull request; `reading` and `looking` come only with the latter. */
export type E2EComparisonResult = {
  repo: string
  runs: E2EComparedRun[]
  reading?: number
  looking?: number
}

const isCount = (v: unknown): v is E2ECount => v === null || (isRecord(v) && allNumbers(v, ['count']))

const haveCounts = (v: unknown, keys: readonly string[]): boolean =>
  isRecord(v) && keys.every((k) => isCount(v[k]))

const isComparedLine = (v: unknown): v is E2EComparedLine =>
  isRecord(v) && allTexts(v, ['list', 'id', 'spec', 'project', 'title'])

const isComparedTool = (v: unknown): v is E2EComparedTool =>
  isRecord(v) &&
  isFramework(v['framework']) &&
  (v['base'] === null || (isRecord(v['base']) && allNumbers(v['base'], ['run_id', 'run_attempt']))) &&
  Array.isArray(v['gaps']) &&
  v['gaps'].every((g) => typeof g === 'string') &&
  (v['totals'] === null || isTotals(v['totals'])) &&
  haveCounts(v['failed'], ['new', 'known', 'unknown', 'fixed']) &&
  haveCounts(v['flaky'], ['new', 'known', 'unknown', 'gone']) &&
  haveCounts(v, ['added', 'removed', 'changed']) &&
  Array.isArray(v['tests']) &&
  v['tests'].every(isComparedLine) &&
  allNumbers(v, ['matched'])

const isComparedRun = (v: unknown): v is E2EComparedRun =>
  isRecord(v) &&
  allNumbers(v, ['run_id', 'run_attempt']) &&
  allTexts(v, ['workflow', 'base_branch']) &&
  typeof v['running'] === 'boolean' &&
  Array.isArray(v['tools']) &&
  v['tools'].every(isComparedTool)

/** Vets what `get_e2e_comparison` answers, for a run and for a pull request. */
export const isE2EComparisonResult = (v: unknown): v is E2EComparisonResult =>
  isRecord(v) &&
  allTexts(v, ['repo']) &&
  Array.isArray(v['runs']) &&
  v['runs'].every(isComparedRun) &&
  ['reading', 'looking'].every((k) => v[k] === undefined || allNumbers(v, [k]))
