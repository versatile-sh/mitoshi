import type {
  E2EAttempt,
  E2EMedia,
  E2ERun,
  E2EStep,
  E2ETest,
  RunRow,
  TestStat,
  Totals,
  TrendDay,
} from './types'

/** Totals for a test of the views, all zero but for `over`. */
export const totals = (over: Partial<Totals> = {}): Totals => ({
  tests: 0,
  passed: 0,
  failed: 0,
  flaky: 0,
  skipped: 0,
  not_run: 0,
  ...over,
})

/** One passed test, changed by `over`. */
export const e2eTest = (over: Partial<E2ETest> = {}): E2ETest => ({
  id: 'a',
  framework: 'playwright',
  spec: 'tests/cart.spec.ts',
  project: 'chromium',
  title_path: ['Cart', 'adds an item'],
  line: 4,
  tags: [],
  outcome: 'passed',
  expected: 'passed',
  duration_ms: 100,
  retries: 0,
  shards: [],
  media_count: 0,
  pictures: 0,
  duplicate: false,
  flaky_reasons: [],
  failure: null,
  broken: false,
  from_attempt: 0,
  quarantine: null,
  ...over,
})

/** The tests of one tool with full detail, changed by `over`. */
export const e2eRun = (over: Partial<E2ERun> = {}): E2ERun => ({
  framework: 'playwright',
  version: '1.66.1',
  source: 'playwright-blob',
  status: 'passed',
  limited: false,
  unavailable: [],
  duration_ms: 1000,
  totals: totals(),
  shards: null,
  specs: [],
  tests: [],
  global_errors: 0,
  failure_groups: [],
  carried: [],
  tests_cut: 0,
  specs_cut: 0,
  ...over,
})

/** One run of five passed tests over the time range, changed by `over`. */
export const runRow = (over: Partial<RunRow> = {}): RunRow => ({
  repo: 'o/r',
  run_id: 7,
  run_attempt: 1,
  run_number: 33,
  workflow: 'examples',
  branch: 'main',
  sha: 'abc',
  at: '',
  framework: 'playwright',
  limited: false,
  duration_ms: 1000,
  projects: [],
  shards: null,
  totals: totals({ tests: 5, passed: 5 }),
  specs: 1,
  partial: false,
  carried: 0,
  actor: '',
  os: [],
  tags: [],
  ...over,
})

/** One day with one clean run of the trend, changed by `over`. */
export const trendDay = (over: Partial<TrendDay> = {}): TrendDay => ({
  day: '2026-12-18',
  at: '2026-12-18T00:00:00Z',
  runs: 1,
  failed_runs: 0,
  pass_rate: 1,
  flaky_rate: null,
  p50_ms: null,
  p95_ms: null,
  tests: null,
  specs: null,
  totals: totals(),
  ...over,
})

/** One test over the time range that always passed, changed by `over`. */
export const testStat = (over: Partial<TestStat> = {}): TestStat => ({
  id: 'a',
  repo: 'o/r',
  framework: 'playwright',
  spec: 'tests/cart.spec.ts',
  project: 'chromium',
  title_path: ['Cart', 'adds an item'],
  runs: 40,
  failed: 0,
  skipped: 0,
  flaky: 0,
  failure_rate: 0,
  flaky_rate: 0,
  p50_ms: 10,
  p95_ms: 10,
  last_outcome: 'passed',
  last_at: '',
  last_run_id: 128,
  last_run_attempt: 1,
  quarantined: false,
  mixed_commits: 0,
  broken: false,
  severity: null,
  quarantine: null,
  ...over,
})

/** One passed attempt without errors, steps or media, changed by `over`. */
export const attempt = (over: Partial<E2EAttempt> = {}): E2EAttempt => ({
  retry: 0,
  status: 'passed',
  started_at: '2026-12-20T10:00:00Z',
  duration_ms: 100,
  worker: 0,
  parallel: 0,
  shard: 0,
  machine: '',
  repeat: 0,
  job_id: 0,
  errors: [],
  steps: [],
  steps_cut: 0,
  fingerprint: '',
  media: [],
  from_attempt: 0,
  ...over,
})

/** One step of an attempt; a step is part of the nearest one before it that is less deep. */
export const e2eStep = (title: string, depth = 0, failed = false): E2EStep => ({
  title,
  category: '',
  depth,
  offset_ms: 0,
  duration_ms: 5,
  failed,
  error: '',
})

/** One screenshot that can be shown, changed by `over`. */
export const media = (over: Partial<E2EMedia> = {}): E2EMedia => ({
  id: 'm1',
  kind: 'image',
  name: 'screen.png',
  group: '',
  role: null,
  composite: false,
  size_bytes: 10,
  inline: true,
  available: true,
  replay: false,
  reason: '',
  expires_at: '',
  ...over,
})
