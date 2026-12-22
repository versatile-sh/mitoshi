import type { SortDir } from '../../../ui'
import type { TestStat, TestsReport } from './types'

/** What names a test among the tests of every repository. */
export const testKey = (t: TestStat): string =>
  [t.repo, t.workflow, t.suite, t.name, t.project ?? '', t.file ?? ''].join('\u0000')

/** Every test of the three rankings of a report, once. */
export const testsOf = ({ slowest, failing, flaky }: TestsReport): TestStat[] => [
  ...new Map([...slowest, ...failing, ...flaky].map((t) => [testKey(t), t])).values(),
]

const figures = {
  p50: (t: TestStat) => t.p50_s,
  p95: (t: TestStat) => t.p95_s,
  runs: (t: TestStat) => t.runs,
  failed: (t: TestStat) => t.failed,
  flaky: (t: TestStat) => t.flaky,
  retries: (t: TestStat) => t.retries,
}

export type TestColumn = 'name' | keyof typeof figures
export type TestSort = { by: TestColumn; dir: SortDir }

/** The slowest test first. */
export const firstSort: TestSort = { by: 'p95', dir: 'desc' }

const byName = (a: TestStat, b: TestStat): number =>
  a.name.localeCompare(b.name) || testKey(a).localeCompare(testKey(b))

/** The tests in the order of one column; equal ones stay in the order of their names. */
export const sortTests = (tests: readonly TestStat[], { by, dir }: TestSort): TestStat[] => {
  const sign = dir === 'asc' ? 1 : -1
  if (by === 'name') return tests.toSorted((a, b) => sign * byName(a, b))
  const read = figures[by]
  return tests.toSorted((a, b) => sign * (read(a) - read(b)) || byName(a, b))
}

/** The order after a click on a column: the same one turns round, another one starts with its largest figure or with A. */
export const sortAfter = (was: TestSort, by: TestColumn): TestSort =>
  was.by === by
    ? { by, dir: was.dir === 'asc' ? 'desc' : 'asc' }
    : { by, dir: by === 'name' ? 'asc' : 'desc' }
