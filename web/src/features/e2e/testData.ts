import type { E2EAttempt, E2EMedia, E2ERun, E2EStep, E2ETest, Totals } from './types'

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
  size_bytes: 10,
  inline: true,
  available: true,
  reason: '',
  expires_at: '',
  ...over,
})
