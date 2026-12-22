import type { Page } from '@playwright/test'
import type {
  ComparedTest,
  PullTests,
  RunComparison,
  TestDelta,
  ToolComparison,
} from '../src/features/e2e/compareTypes'
import type { PageCase } from './pages'

const LISTED = 100

const edited =
  <T>(path: string, edit: (body: T) => T) =>
  async (page: Page) => {
    await page.route(`**/demo/${path}.json`, async (route) => {
      const response = await route.fetch()
      await route.fulfill({ response, json: edit((await response.json()) as T) })
    })
  }

const nothing: TestDelta = { count: 0, partial: false, tests: [] }
const unknown = { new: null, known: null, unknown: null }

const allPassed = { tests: 24, passed: 23, failed: 0, flaky: 0, skipped: 1, not_run: 0 }

const same = (c: RunComparison): RunComparison => ({
  ...c,
  running: false,
  coverage: [],
  runs: c.runs.map((t) => ({
    ...t,
    base: t.base && { ...t.base, totals: allPassed },
    gaps: [],
    totals: allPassed,
    failed: { new: nothing, known: nothing, unknown: nothing, fixed: nothing },
    flaky: { new: nothing, known: nothing, unknown: nothing, gone: nothing },
    added: nothing,
    removed: nothing,
    changed: nothing,
  })),
})

const copies = (test: ComparedTest, count: number): TestDelta => ({
  count,
  partial: false,
  tests: Array.from({ length: Math.min(count, LISTED) }, (_, i) => ({
    ...test,
    id: `${test.id.slice(0, -3)}${String(i).padStart(3, '0')}`,
    title_path: [...test.title_path, `with ${i + 1} items in the cart and a long list of delivery addresses`],
  })),
})

const grown = (list: TestDelta | null, count: number): TestDelta | null =>
  list?.tests[0] ? copies(list.tests[0], count) : list

const long = (c: RunComparison): RunComparison => ({
  ...c,
  runs: c.runs.map((t) => ({
    ...t,
    failed: { ...t.failed, new: grown(t.failed.new, 240), fixed: grown(t.failed.fixed, 14) },
    flaky: { ...t.flaky, new: grown(t.flaky.new, 3) },
  })),
})

const full = (c: RunComparison): RunComparison => ({
  ...c,
  runs: c.runs.map((t) => {
    const test = t.failed.new?.tests[0]
    if (!test) return t
    const list = (name: string): TestDelta => copies({ ...test, id: name.padEnd(32, '0') }, 240)
    return {
      ...t,
      failed: { new: list('a1'), known: list('a2'), unknown: list('a3'), fixed: list('a4') },
      flaky: { new: list('b1'), known: list('b2'), unknown: list('b3'), gone: list('b4') },
      added: list('c1'),
      removed: list('c2'),
      changed: list('c3'),
    }
  }),
})

const named = (test: ComparedTest): ComparedTest => ({ ...test, error: '' })
const withoutErrors = (list: TestDelta | null): TestDelta | null =>
  list && { ...list, tests: list.tests.map(named) }

const closed = (c: RunComparison): RunComparison => ({
  ...c,
  can_read_detail: false,
  runs: c.runs.map((t) => ({
    ...t,
    failed: {
      new: withoutErrors(t.failed.new),
      known: withoutErrors(t.failed.known),
      unknown: withoutErrors(t.failed.unknown),
      fixed: withoutErrors(t.failed.fixed),
    },
    flaky: { ...t.flaky, new: withoutErrors(t.flaky.new) },
  })),
})

const lostTool = (t: ToolComparison): ToolComparison => ({
  ...t,
  framework: 'cypress',
  gaps: ['no_report'],
  duration_ms: null,
  totals: { tests: 0, passed: 0, failed: 0, flaky: 0, skipped: 0, not_run: 0 },
  failed: { ...unknown, fixed: null },
  flaky: { ...unknown, gone: null },
  added: null,
  removed: null,
  changed: null,
})

const withLostTool = (c: RunComparison): RunComparison => ({
  ...c,
  running: false,
  runs: c.runs.flatMap((t) => [t, lostTool(t)]),
})

const withoutBase = (c: RunComparison): RunComparison => ({
  ...c,
  base_branch: 'release/2026.12',
  runs: c.runs.map((t) => ({
    ...t,
    base: null,
    no_base: 'no_report',
    looked: 10,
    failed: { new: null, known: null, unknown: t.failed.new, fixed: null },
    flaky: { new: null, known: null, unknown: t.flaky.new, gone: null },
    added: null,
  })),
})

const silent = (c: RunComparison, over: Partial<RunComparison>): RunComparison => ({
  ...c,
  coverage: [],
  runs: [],
  ...over,
})

const eachRun = (edit: (c: RunComparison) => RunComparison) => (p: PullTests) => ({
  ...p,
  runs: p.runs.map(edit),
})

const RUN_COMPARISON = 'run/e2e/compare'
const PULL_TESTS = 'pr/e2e-712'

/** The comparison of browser tests in the states that the demo data does not have, for the run and the pull request it belongs to. */
export const comparePages = (runTests: string, pull: string): PageCase[] => [
  { id: 'run-tests-compare-filtered', hash: `${runTests}&view=compare&outcome=failed&project=chromium` },
  { id: 'run-tests-compare-same', hash: `${runTests}&view=compare`, mock: edited(RUN_COMPARISON, same) },
  {
    id: 'run-tests-compare-long',
    hash: `${runTests}&view=compare`,
    mock: edited<RunComparison>(RUN_COMPARISON, (c) => withLostTool(closed(long(c)))),
  },
  { id: 'run-tests-compare-full', hash: `${runTests}&view=compare`, mock: edited(RUN_COMPARISON, full) },
  { id: 'pr-tests-same', hash: pull, mock: edited(PULL_TESTS, eachRun(same)) },
  {
    id: 'pr-tests-long',
    hash: pull,
    mock: edited(
      PULL_TESTS,
      eachRun((c) => withLostTool(closed(long(c)))),
    ),
  },
  {
    id: 'pr-tests-reading',
    hash: pull,
    mock: edited<PullTests>(PULL_TESTS, (p) => ({ ...p, runs: [], reading: 2, not_read: 0 })),
  },
  {
    id: 'pr-tests-partly',
    hash: pull,
    mock: edited<PullTests>(PULL_TESTS, (p) => ({
      ...p,
      runs: p.runs.flatMap((c) => [
        withoutBase(c),
        silent(c, { run_id: c.run_id + 1, run_number: 88, workflow: 'nightly browsers', running: true }),
        silent(c, { run_id: c.run_id + 2, run_number: 412, workflow: 'visual', running: false }),
      ]),
      reading: 1,
      not_read: 3,
    })),
  },
]
