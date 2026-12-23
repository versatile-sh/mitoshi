import type { FlakyBand } from '../../app/route'
import type { Quarantine } from '../flaky/types'
import type { ForecastAnswer } from './forecast'
import type { MachineReport } from './machines'

export const outcomes = ['failed', 'flaky', 'not_run', 'skipped', 'passed'] as const
/** The final result of one test after its retries, worst first. */
export type Outcome = (typeof outcomes)[number]

export const attemptStatuses = ['passed', 'failed', 'timed_out', 'interrupted', 'skipped'] as const
export type AttemptStatus = (typeof attemptStatuses)[number]

export const failureAges = ['new', 'known', 'unknown'] as const
/** How a failure compares with the newest earlier result of the same test on the base branch. */
export type FailureAge = (typeof failureAges)[number]

export const flakySigns = ['retry_in_run', 'mixed_on_commit'] as const
/** The two separate signs of a flaky test: it passed on a retry, or one commit both failed and passed it. */
export type FlakySign = (typeof flakySigns)[number]

/** The id of the tool that ran the tests: `playwright`, `go`, `pytest` and so on, or a name this page does not know. */
export type Framework = string

/** Counts of tests by outcome; `flaky` and `not_run` are null when the report cannot tell. */
export type Totals = {
  tests: number
  passed: number
  failed: number
  flaky: number | null
  skipped: number
  not_run: number | null
}

/** Something the scan left out: `framework` is null when it concerns every tool; `names` and `patterns` come only with `other_names`. */
export type CoverageNote = {
  reason: string
  artifact: string
  framework: Framework | null
  shard: number
  count: number
  names: string[]
  patterns: string[]
}

export type Shards = { total: number; reported: number[]; missing: number[] }

/** What a tool keeps of one earlier attempt of the run: the shards without a newer report, and how many spec files and tests in all. */
export type Carried = { from_attempt: number; shards: number[]; specs: number; tests: number }

/** One spec file under one project; `not_run_reason` is why no machine started it, empty for one that ran. `from_attempt`, here and below, is the earlier attempt of the run a result is from, 0 for one of this attempt. */
export type E2ESpec = {
  path: string
  project: string
  shards: number[]
  duration_ms: number
  totals: Totals
  not_run_reason: string
  from_attempt: number
  framework: Framework
}

export type E2ETest = {
  id: string
  framework: Framework
  spec: string
  project: string
  title_path: string[]
  line: number
  tags: string[]
  outcome: Outcome
  expected: string
  duration_ms: number | null
  retries: number | null
  shards: number[]
  media_count: number
  pictures: number
  duplicate: boolean
  flaky_reasons: FlakySign[]
  failure: FailureAge | null
  broken: boolean
  from_attempt: number
  quarantine: Quarantine | null
}

/** One cause in the report of a tool: `message` is the text of the failure of the first test, `others` has by test id the texts that differ from it. */
export type FailureGroup = {
  id: string
  message: string
  others: Readonly<Record<string, string>>
  count: number
  tests: string[]
  framework: Framework
}

/** The first tests of a run that a filter takes, and how many it takes in all. */
export type E2ERunTests = { tests: E2ETest[]; total: number }

/** What one tool did in a run; `tests_cut` and `specs_cut` count what a big run has besides the lists. */
export type E2ERun = {
  framework: Framework
  version: string
  source: string
  status: string
  limited: boolean
  unavailable: string[]
  duration_ms: number | null
  totals: Totals
  shards: Shards | null
  specs: E2ESpec[]
  tests: E2ETest[]
  global_errors: number
  failure_groups: FailureGroup[]
  carried: Carried[]
  tests_cut: number
  specs_cut: number
}

/** A Jira project an issue can be opened in: the address of its site and the numbers of the project and the issue type. */
export type JiraProject = { site: string; project: number; issue_type: number }

/** The tests of a run by tool; `base_branch` is what its failures were compared with, empty when that branch has no earlier result. */
export type E2EReport = {
  repo: string
  run_id: number
  run_attempt: number
  runs: E2ERun[]
  coverage: CoverageNote[]
  machines?: MachineReport[]
  base_branch: string
  can_read_detail: boolean
  jira: JiraProject | null
}

export type E2EError = { message: string; stack: string; snippet: string; file: string; line: number }

export type E2EStep = {
  title: string
  category: string
  depth: number
  offset_ms: number | null
  duration_ms: number
  failed: boolean
  error: string
}

export type MediaKind = 'image' | 'video' | 'trace' | 'replay' | 'other'
export type MediaRole = 'expected' | 'actual' | 'diff'

export type E2EMedia = {
  id: string
  kind: MediaKind
  name: string
  group: string
  role: MediaRole | null
  composite: boolean
  size_bytes: number
  inline: boolean
  available: boolean
  replay: boolean
  reason: string
  expires_at: string
}

export type E2EAttempt = {
  retry: number
  status: AttemptStatus
  started_at: string | null
  duration_ms: number | null
  worker: number | null
  parallel: number | null
  shard: number
  machine: string
  repeat: number
  job_id: number
  errors: E2EError[]
  steps: E2EStep[]
  steps_cut: number
  fingerprint: string
  media: E2EMedia[]
  from_attempt: number
}

export type E2ETestDetail = {
  framework: Framework
  source: string
  unavailable: string[]
  test: E2ETest
  attempts: E2EAttempt[]
  spec_media: E2EMedia[]
}

export type Span = {
  test: string
  spec: string
  project: string
  title: string
  attempt: number
  retry: number
  status: AttemptStatus
  offset_ms: number
  duration_ms: number
}

/** One worker of one machine; `from_attempt` is the earlier attempt of the run that did its work, 0 for the one on screen. */
export type Lane = {
  id: string
  framework: Framework
  label: string
  shard: number
  machine: string
  parallel: number | null
  job_id: number
  busy_ms: number
  from_attempt: number
  spans: Span[]
}

export type E2ETimeline = {
  duration_ms: number
  unit: 'test' | 'spec'
  unavailable: boolean
  lanes: Lane[]
  truncated: number
  machines: ForecastAnswer[]
}

export type Coverage = {
  repos: number
  runs: number
  runs_limited: number
  runs_missing_shards: number
  truncated: boolean
  runs_per_repo: number
  stored_history: boolean
}

/** What one tool did in one attempt of a run, `partial` when tests are missing from it; `carried` counts the tests that kept an earlier result, and `totals` leaves them out. */
export type RunRow = {
  repo: string
  run_id: number
  run_attempt: number
  run_number: number
  workflow: string
  branch: string
  sha: string
  at: string
  framework: Framework
  limited: boolean
  duration_ms: number | null
  projects: string[]
  shards: Shards | null
  totals: Totals
  specs: number
  partial: boolean
  carried: number
  actor: string
  os: string[]
  tags: string[]
}

/** The runs of one UTC day, or of one hour from `at`; `tests` and `specs` are the median size of a run, null when every run misses a part, and `totals` adds the tests of every run. */
export type TrendDay = {
  day: string
  at: string
  runs: number
  failed_runs: number
  pass_rate: number | null
  flaky_rate: number | null
  p50_ms: number | null
  p95_ms: number | null
  tests: number | null
  specs: number | null
  totals: Totals
}

/** What the runs of a time range can be narrowed to, before any filter. */
export type Facets = {
  frameworks: string[]
  branches: string[]
  projects: string[]
  tags: string[]
  os: string[]
  actors: string[]
}

export type E2EFleet = {
  runs: RunRow[]
  run_count: number
  pass_rate: number | null
  flaky_rate: number | null
  p50_ms: number | null
  p95_ms: number | null
  totals: Totals
  trend: TrendDay[]
  facets: Facets
  coverage: Coverage
  next: string
}

type Stat = {
  repo: string
  framework: Framework
  runs: number
  failed: number
  flaky: number | null
  failure_rate: number
  flaky_rate: number | null
  p50_ms: number | null
  p95_ms: number | null
  last_outcome: Outcome
  last_at: string
}

export type SpecStat = Stat & { path: string; projects: string[]; tests: number }

/** One stack of one repository over the time range; `tests` is the size of its newest whole run. */
export type SuiteStat = Stat & { tests: number | null; last_run_id: number; last_run_attempt: number }

export type TestStat = Stat & {
  id: string
  spec: string
  project: string
  title_path: string[]
  skipped: number
  last_run_id: number
  last_run_attempt: number
  quarantined: boolean
  mixed_commits: number
  broken: boolean
  severity: FlakyBand | null
  quarantine: Quarantine | null
}

/** How many flaky tests each band has, before a filter by band. */
export type Severity = Record<FlakyBand, number>

/** Why the tests of a run failed, over every tool, as the server gives it to an assistant; `total` counts the causes that are not listed too. */
export type E2ECauses = { causes: unknown[]; total: number }

export type E2ESuites = { suites: SuiteStat[]; total: number; coverage: Coverage; next: string }
export type E2ESpecs = { specs: SpecStat[]; total: number; coverage: Coverage; next: string }
/** Of the tests that failed, how many failed in their newest result too, and how many are set aside, which count only there. */
export type StillFailing = { still: number; quarantined: number }

export type E2ETests = {
  tests: TestStat[]
  total: number
  severity: Severity | null
  failing: StillFailing | null
  coverage: Coverage
  next: string
}

export type PastResult = {
  run_id: number
  run_attempt: number
  run_number: number
  workflow: string
  branch: string
  sha: string
  at: string
  outcome: Outcome
  duration_ms: number | null
  retries: number | null
}

export type E2EHistory = {
  repo: string
  test: TestStat
  results: PastResult[]
  first_failing: PastResult | null
  projects: TestStat[]
  truncated: boolean
}
