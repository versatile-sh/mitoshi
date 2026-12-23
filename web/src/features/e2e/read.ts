import { flakyBands } from '../../app/route'
import { safeHref } from '../../lib/safeHref'
import { asRecord, list, num, numOrNull, str, texts, type Json } from '../../model/read'
import { readQuarantine } from '../flaky/types'
import { readForecast } from './forecast'
import { readMachines } from './machines'
import {
  attemptStatuses,
  failureAges,
  flakySigns,
  outcomes,
  type Carried,
  type Coverage,
  type E2EAttempt,
  type E2EError,
  type E2EFleet,
  type E2EHistory,
  type E2EMedia,
  type E2EReport,
  type E2ERun,
  type E2ERunTests,
  type E2ESpec,
  type E2ESpecs,
  type E2EStep,
  type E2ECauses,
  type E2ESuites,
  type E2ETest,
  type E2ETestDetail,
  type E2ETests,
  type E2ETimeline,
  type Facets,
  type Framework,
  type JiraProject,
  type MediaKind,
  type MediaRole,
  type PastResult,
  type RunRow,
  type Severity,
  type StillFailing,
  type Shards,
  type SpecStat,
  type SuiteStat,
  type TestStat,
  type Totals,
  type TrendDay,
} from './types'

const kinds: readonly MediaKind[] = ['image', 'video', 'trace', 'replay', 'other']
const roles: readonly MediaRole[] = ['expected', 'actual', 'diff']

const known = <T extends string>(all: readonly T[], v: unknown): T | null => all.find((x) => x === v) ?? null

const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v ? v : null)

const textsById = (v: unknown): Record<string, string> =>
  Object.fromEntries(
    Object.entries(asRecord(v)).flatMap(([id, text]) => (str(text) ? [[id, str(text)]] : [])),
  )

const nums = (v: unknown): number[] =>
  Array.isArray(v) ? v.filter((x): x is number => typeof x === 'number' && Number.isFinite(x)) : []

/** Reads the tool of a report. */
export const framework = (v: unknown): Framework => str(v)

const totals = (v: unknown): Totals => {
  const o = asRecord(v)
  return {
    tests: num(o['tests']),
    passed: num(o['passed']),
    failed: num(o['failed']),
    flaky: numOrNull(o['flaky']),
    skipped: num(o['skipped']),
    not_run: numOrNull(o['not_run']),
  }
}

export { framework as readFramework, totals as readTotals }

const shards = (v: unknown): Shards | null => {
  if (v === null || v === undefined) return null
  const o = asRecord(v)
  return { total: num(o['total']), reported: nums(o['reported']), missing: nums(o['missing']) }
}

const spec = (o: Json, tool: Framework): E2ESpec => ({
  framework: tool,
  path: str(o['path']),
  project: str(o['project']),
  shards: nums(o['shards']),
  duration_ms: num(o['duration_ms']),
  totals: totals(o['totals']),
  not_run_reason: str(o['not_run_reason']),
  from_attempt: num(o['from_attempt']),
})

const jira = (v: unknown): JiraProject | null => {
  const o = asRecord(v)
  const site = safeHref(str(o['site'])) ?? ''
  return site ? { site, project: num(o['project']), issue_type: num(o['issue_type']) } : null
}

/** Reads one test row of `tool`; a missing fact gets its empty value and an unknown number stays null. */
export const readTestRow = (o: Json, tool = framework(o['framework'])): E2ETest => ({
  id: str(o['id']),
  framework: tool,
  spec: str(o['spec']),
  project: str(o['project']),
  title_path: texts(o['title_path']),
  line: num(o['line']),
  tags: texts(o['tags']),
  outcome: known(outcomes, o['outcome']) ?? 'not_run',
  expected: str(o['expected']),
  duration_ms: numOrNull(o['duration_ms']),
  retries: numOrNull(o['retries']),
  shards: nums(o['shards']),
  media_count: num(o['media_count']),
  pictures: num(o['pictures']),
  duplicate: o['duplicate'] === true,
  flaky_reasons: flakySigns.filter((s) => texts(o['flaky_reasons']).includes(s)),
  failure: known(failureAges, o['failure']),
  broken: o['broken'] === true,
  from_attempt: num(o['from_attempt']),
  quarantine: readQuarantine(o['quarantine']) ?? null,
})

/** Reads what a report keeps of each earlier attempt of the run. */
export const readCarried = (v: unknown): Carried[] =>
  list(v).map((o) => ({
    from_attempt: num(o['from_attempt']),
    shards: nums(o['shards']),
    specs: num(o['specs']),
    tests: num(o['tests']),
  }))

const run = (o: Json): E2ERun => ({
  framework: framework(o['framework']),
  version: str(o['version']),
  source: str(o['source']),
  status: str(o['status']),
  limited: o['limited'] === true,
  unavailable: texts(o['unavailable']),
  duration_ms: numOrNull(o['duration_ms']),
  totals: totals(o['totals']),
  shards: shards(o['shards']),
  specs: list(o['specs']).map((s) => spec(s, framework(o['framework']))),
  tests: list(o['tests']).map((t) => readTestRow(t, framework(o['framework']))),
  global_errors: num(o['global_errors']),
  failure_groups: list(o['failure_groups']).map((g) => ({
    id: str(g['id']),
    message: str(g['message']),
    others: textsById(g['others']),
    count: num(g['count']),
    tests: texts(g['tests']),
    framework: framework(o['framework']),
  })),
  carried: readCarried(o['carried']),
  tests_cut: num(o['tests_cut']),
  specs_cut: num(o['specs_cut']),
})

/** Reads the tests of a run that a filter takes, each with its own tool. */
export const readRunTests = (body: unknown): E2ERunTests => {
  const o = asRecord(body)
  return { tests: list(o['tests']).map((t) => readTestRow(t)), total: num(o['total']) }
}

/** Reads the tests of one run; anything malformed is dropped and an unknown number stays null. */
export const readReport = (body: unknown): E2EReport => {
  const o = asRecord(body)
  const machines = readMachines(o['machines'], totals)
  return {
    repo: str(o['repo']),
    run_id: num(o['run_id']),
    run_attempt: num(o['run_attempt']),
    ...(machines ? { machines } : {}),
    runs: list(o['runs']).map(run),
    coverage: list(o['coverage']).map((c) => ({
      reason: str(c['reason']),
      artifact: str(c['artifact']),
      framework: c['framework'] ? framework(c['framework']) : null,
      shard: num(c['shard']),
      count: num(c['count']),
      names: texts(c['names']),
      patterns: texts(c['patterns']),
    })),
    base_branch: str(o['base_branch']),
    can_read_detail: o['can_read_detail'] === true,
    jira: jira(o['jira']),
  }
}

const error = (o: Json): E2EError => ({
  message: str(o['message']),
  stack: str(o['stack']),
  snippet: str(o['snippet']),
  file: str(o['file']),
  line: num(o['line']),
})

const step = (o: Json): E2EStep => ({
  title: str(o['title']),
  category: str(o['category']),
  depth: num(o['depth']),
  offset_ms: numOrNull(o['offset_ms']),
  duration_ms: num(o['duration_ms']),
  failed: o['failed'] === true,
  error: str(o['error']),
})

const media = (o: Json): E2EMedia => ({
  id: str(o['id']),
  kind: known(kinds, o['kind']) ?? 'other',
  name: str(o['name']),
  group: str(o['group']),
  role: known(roles, o['role']),
  composite: o['composite'] === true,
  size_bytes: num(o['size_bytes']),
  inline: o['inline'] === true,
  available: o['available'] === true,
  replay: o['replay'] === true,
  reason: str(o['reason']),
  expires_at: str(o['expires_at']),
})

const attempt = (o: Json): E2EAttempt => ({
  retry: num(o['retry']),
  status: known(attemptStatuses, o['status']) ?? 'interrupted',
  started_at: strOrNull(o['started_at']),
  duration_ms: numOrNull(o['duration_ms']),
  worker: numOrNull(o['worker']),
  parallel: numOrNull(o['parallel']),
  shard: num(o['shard']),
  machine: str(o['machine']),
  repeat: num(o['repeat']),
  job_id: num(o['job_id']),
  errors: list(o['errors']).map(error),
  steps: list(o['steps']).map(step),
  steps_cut: num(o['steps_cut']),
  fingerprint: str(o['fingerprint']),
  media: list(o['media']).map(media),
  from_attempt: num(o['from_attempt']),
})

/** Reads one test with its attempts. */
export const readTestDetail = (body: unknown): E2ETestDetail => {
  const o = asRecord(body)
  return {
    framework: framework(o['framework']),
    source: str(o['source']),
    unavailable: texts(o['unavailable']),
    test: readTestRow(asRecord(o['test'])),
    attempts: list(o['attempts']).map(attempt),
    spec_media: list(o['spec_media']).map(media),
  }
}

/** Reads the lanes of a run. */
export const readTimeline = (body: unknown): E2ETimeline => {
  const o = asRecord(body)
  return {
    duration_ms: num(o['duration_ms']),
    unit: o['unit'] === 'spec' ? 'spec' : 'test',
    unavailable: o['unavailable'] === true,
    lanes: list(o['lanes']).map((l) => ({
      id: str(l['id']),
      framework: framework(l['framework']),
      label: str(l['label']),
      shard: num(l['shard']),
      machine: str(l['machine']),
      parallel: numOrNull(l['parallel']),
      job_id: num(l['job_id']),
      busy_ms: num(l['busy_ms']),
      from_attempt: num(l['from_attempt']),
      spans: list(l['spans']).map((s) => ({
        test: str(s['test']),
        spec: str(s['spec']),
        project: str(s['project']),
        title: str(s['title']),
        attempt: num(s['attempt']),
        retry: num(s['retry']),
        status: known(attemptStatuses, s['status']) ?? 'interrupted',
        offset_ms: num(s['offset_ms']),
        duration_ms: num(s['duration_ms']),
      })),
    })),
    truncated: num(o['truncated']),
    machines: list(o['machines']).map((m) => readForecast(framework(m['framework']), m)),
  }
}

/** Reads how many runs fed a list over time. */
export const coverage = (v: unknown): Coverage => {
  const o = asRecord(v)
  return {
    repos: num(o['repos']),
    runs: num(o['runs']),
    runs_limited: num(o['runs_limited']),
    runs_missing_shards: num(o['runs_missing_shards']),
    truncated: o['truncated'] === true,
    runs_per_repo: num(o['runs_per_repo']),
    stored_history: o['stored_history'] === true,
  }
}

/** Reads one run of the fleet list. */
export const readRunRow = (o: Json): RunRow => ({
  repo: str(o['repo']),
  run_id: num(o['run_id']),
  run_attempt: num(o['run_attempt']),
  run_number: num(o['run_number']),
  workflow: str(o['workflow']),
  branch: str(o['branch']),
  sha: str(o['sha']),
  at: str(o['at']),
  framework: framework(o['framework']),
  limited: o['limited'] === true,
  duration_ms: numOrNull(o['duration_ms']),
  projects: texts(o['projects']),
  shards: shards(o['shards']),
  totals: totals(o['totals']),
  specs: num(o['specs']),
  partial: o['partial'] === true,
  carried: num(o['carried']),
  actor: str(o['actor']),
  os: texts(o['os']),
  tags: texts(o['tags']),
})

const trendDay = (d: Json): TrendDay => ({
  day: str(d['day']),
  at: str(d['at']),
  runs: num(d['runs']),
  failed_runs: num(d['failed_runs']),
  pass_rate: numOrNull(d['pass_rate']),
  flaky_rate: numOrNull(d['flaky_rate']),
  p50_ms: numOrNull(d['p50_ms']),
  p95_ms: numOrNull(d['p95_ms']),
  tests: numOrNull(d['tests']),
  specs: numOrNull(d['specs']),
  totals: totals(d['totals']),
})

const facets = (v: unknown): Facets => {
  const o = asRecord(v)
  return {
    frameworks: texts(o['frameworks']),
    branches: texts(o['branches']),
    projects: texts(o['projects']),
    tags: texts(o['tags']),
    os: texts(o['os']),
    actors: texts(o['actors']),
  }
}

const stillFailing = (v: unknown): StillFailing | null => {
  if (v === null || v === undefined) return null
  const o = asRecord(v)
  return { still: num(o['still']), quarantined: num(o['quarantined']) }
}

/** Reads the runs with test results of the fleet or of one repository. */
export const readFleet = (body: unknown): E2EFleet => {
  const o = asRecord(body)
  return {
    runs: list(o['runs']).map(readRunRow),
    run_count: num(o['run_count']),
    pass_rate: numOrNull(o['pass_rate']),
    flaky_rate: numOrNull(o['flaky_rate']),
    p50_ms: numOrNull(o['p50_ms']),
    p95_ms: numOrNull(o['p95_ms']),
    totals: totals(o['totals']),
    trend: list(o['trend']).map(trendDay),
    facets: facets(o['facets']),
    coverage: coverage(o['coverage']),
    next: str(o['next']),
  }
}

const stat = (o: Json) => ({
  repo: str(o['repo']),
  framework: framework(o['framework']),
  runs: num(o['runs']),
  failed: num(o['failed']),
  flaky: numOrNull(o['flaky']),
  failure_rate: num(o['failure_rate']),
  flaky_rate: numOrNull(o['flaky_rate']),
  p50_ms: numOrNull(o['p50_ms']),
  p95_ms: numOrNull(o['p95_ms']),
  last_outcome: known(outcomes, o['last_outcome']) ?? ('not_run' as const),
  last_at: str(o['last_at']),
})

const specStat = (o: Json): SpecStat => ({
  ...stat(o),
  path: str(o['path']),
  projects: texts(o['projects']),
  tests: num(o['tests']),
})

const suiteStat = (o: Json): SuiteStat => ({
  ...stat(o),
  tests: numOrNull(o['tests']),
  last_run_id: num(o['last_run_id']),
  last_run_attempt: num(o['last_run_attempt']),
})

const testStat = (o: Json): TestStat => ({
  ...stat(o),
  id: str(o['id']),
  spec: str(o['spec']),
  project: str(o['project']),
  title_path: texts(o['title_path']),
  skipped: num(o['skipped']),
  last_run_id: num(o['last_run_id']),
  last_run_attempt: num(o['last_run_attempt']),
  quarantined: o['quarantined'] === true,
  mixed_commits: num(o['mixed_commits']),
  broken: o['broken'] === true,
  severity: known(flakyBands, o['severity']),
  quarantine: readQuarantine(o['quarantine']) ?? null,
})

const severity = (v: unknown): Severity | null => {
  if (v === null || v === undefined) return null
  const o = asRecord(v)
  return { often: num(o['often']), sometimes: num(o['sometimes']), rarely: num(o['rarely']) }
}

export const readCauses = (body: unknown): E2ECauses => {
  const o = asRecord(body)
  return { causes: list(o['causes']), total: num(o['total']) }
}

export const readSuites = (body: unknown): E2ESuites => {
  const o = asRecord(body)
  return {
    suites: list(o['suites']).map(suiteStat),
    total: num(o['total']),
    coverage: coverage(o['coverage']),
    next: str(o['next']),
  }
}

export const readSpecs = (body: unknown): E2ESpecs => {
  const o = asRecord(body)
  return {
    specs: list(o['specs']).map(specStat),
    total: num(o['total']),
    coverage: coverage(o['coverage']),
    next: str(o['next']),
  }
}

export const readTests = (body: unknown): E2ETests => {
  const o = asRecord(body)
  return {
    tests: list(o['tests']).map(testStat),
    total: num(o['total']),
    severity: severity(o['severity']),
    failing: stillFailing(o['failing']),
    coverage: coverage(o['coverage']),
    next: str(o['next']),
  }
}

/** Reads one past result of a test. */
export const readPast = (o: Json): PastResult => ({
  run_id: num(o['run_id']),
  run_attempt: num(o['run_attempt']),
  run_number: num(o['run_number']),
  workflow: str(o['workflow']),
  branch: str(o['branch']),
  sha: str(o['sha']),
  at: str(o['at']),
  outcome: known(outcomes, o['outcome']) ?? 'not_run',
  duration_ms: numOrNull(o['duration_ms']),
  retries: numOrNull(o['retries']),
})

/** Reads the past results of one test. */
export const readHistory = (body: unknown): E2EHistory => {
  const o = asRecord(body)
  return {
    repo: str(o['repo']),
    test: testStat(asRecord(o['test'])),
    results: list(o['results']).map(readPast),
    first_failing: o['first_failing'] ? readPast(asRecord(o['first_failing'])) : null,
    projects: list(o['projects']).map(testStat),
    truncated: o['truncated'] === true,
  }
}
