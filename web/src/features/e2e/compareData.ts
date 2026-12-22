import type {
  CompareBase,
  ComparedTest,
  PullTests,
  RunComparison,
  TestDelta,
  ToolComparison,
} from './compareTypes'
import { totals } from './testData'

/** One test that passed in both runs, changed by `over`; made for tests of the comparison. */
export const comparedTest = (over: Partial<ComparedTest> = {}): ComparedTest => ({
  id: 'a',
  framework: 'playwright',
  spec: 'tests/cart.spec.ts',
  project: 'chromium',
  title_path: ['Cart', 'adds an item'],
  outcome: 'passed',
  base_outcome: 'passed',
  duration_ms: 100,
  base_duration_ms: 90,
  failure: null,
  broken: false,
  flaky_reasons: [],
  added: false,
  spec_changed: false,
  from_attempt: 0,
  error: '',
  quarantine: null,
  ...over,
})

/** A whole list of these tests, changed by `over`. */
export const delta = (tests: ComparedTest[] = [], over: Partial<TestDelta> = {}): TestDelta => ({
  count: tests.length,
  partial: false,
  tests,
  ...over,
})

/** Run 41 on the base branch with every test it should have, changed by `over`. */
export const compareBase = (over: Partial<CompareBase> = {}): CompareBase => ({
  run_id: 70,
  run_attempt: 1,
  run_number: 41,
  sha: '0123456789abcdef',
  at: '2026-12-20T10:00:00Z',
  duration_ms: 31_000,
  totals: totals({ tests: 5, passed: 5 }),
  gaps: [],
  ...over,
})

/** One tool with a whole base and nothing that differs, changed by `over`. */
export const toolComparison = (over: Partial<ToolComparison> = {}): ToolComparison => ({
  framework: 'playwright',
  base: compareBase(),
  no_base: '',
  looked: 0,
  gaps: [],
  duration_ms: 34_000,
  totals: totals({ tests: 5, passed: 5 }),
  failed: { new: delta(), known: delta(), unknown: delta(), fixed: delta() },
  flaky: { new: delta(), known: delta(), unknown: delta(), gone: delta() },
  added: delta(),
  removed: delta(),
  changed: delta(),
  ...over,
})

/** The comparison of a finished run of pull request 7 with `main`, one entry per tool given. */
export const runComparison = (
  runs: ToolComparison[] = [toolComparison()],
  over: Partial<RunComparison> = {},
): RunComparison => ({
  repo: 'o/r',
  run_id: 71,
  run_attempt: 1,
  run_number: 42,
  workflow: 'e2e',
  running: false,
  base_branch: 'main',
  pull_request: 7,
  runs,
  coverage: [],
  can_read_detail: true,
  ...over,
})

/** The tests of pull request 7 with nothing left to read, changed by `over`. */
export const pullTests = (runs: RunComparison[] = [], over: Partial<PullTests> = {}): PullTests => ({
  repo: 'o/r',
  number: 7,
  sha: 'fedcba9876543210',
  runs,
  reading: 0,
  looking: 0,
  not_read: 0,
  ...over,
})
