import { flakyBands, type ResultFocus } from '../../app/route'
import { isAside } from './derive'
import type { E2EErrors } from './errorStats'
import type {
  Coverage,
  E2EFleet,
  E2ESpecs,
  E2ESuites,
  E2ETests,
  Facets,
  Outcome,
  RunRow,
  Severity,
  SuiteStat,
  TestStat,
  Totals,
  TrendDay,
} from './types'

type By = ResultFocus & {
  repo: string
  since?: string
  until?: string
  sort?: 'all' | 'failing' | 'flaky' | 'slowest'
  limit?: number
  cursor?: string
}

const cut = <T>(rows: readonly T[], { limit = rows.length, cursor }: By): { page: T[]; next: string } => {
  const from = Number(cursor || 0)
  const to = from + limit
  return { page: rows.slice(from, to), next: to < rows.length ? String(to) : '' }
}

const has = (values: readonly string[], wanted: string | undefined): boolean =>
  !wanted || values.includes(wanted)

const part = (count: number, of: number): number | null =>
  of > 0 ? Math.round((count / of) * 10_000) / 10_000 : null

const ranked = (values: readonly number[], share: number): number | null => {
  const sorted = values.toSorted((a, b) => a - b)
  return sorted[Math.max(1, Math.ceil(share * sorted.length)) - 1] ?? null
}

const known = (a: number | null, b: number | null): number | null => (a === null ? b : a + (b ?? 0))

const nothing: Totals = { tests: 0, passed: 0, failed: 0, flaky: null, skipped: 0, not_run: null }

const added = (a: Totals, b: Totals): Totals => ({
  tests: a.tests + b.tests,
  passed: a.passed + b.passed,
  failed: a.failed + b.failed,
  flaky: known(a.flaky, b.flaky),
  skipped: a.skipped + b.skipped,
  not_run: known(a.not_run, b.not_run),
})

const isFailed = (r: RunRow): boolean => r.totals.failed > 0
const isFlaky = (r: RunRow): boolean => (r.totals.flaky ?? 0) > 0

const figures = (runs: readonly RunRow[]) => {
  const telling = runs.filter((r) => r.totals.flaky !== null)
  const times = runs.flatMap((r) => (r.duration_ms === null ? [] : [r.duration_ms]))
  return {
    pass_rate: part(runs.filter((r) => !isFailed(r)).length, runs.length),
    flaky_rate: part(telling.filter(isFlaky).length, telling.length),
    p50_ms: ranked(times, 0.5),
    p95_ms: ranked(times, 0.95),
    totals: runs.map((r) => r.totals).reduce(added, nothing),
  }
}

const grouped = <T>(rows: readonly T[], keyOf: (row: T) => string): Map<string, T[]> => {
  const out = new Map<string, T[]>()
  for (const row of rows) out.set(keyOf(row), [...(out.get(keyOf(row)) ?? []), row])
  return out
}

const sizeOf = (runs: readonly RunRow[]): Pick<TrendDay, 'tests' | 'specs'> => {
  const whole = [...grouped(runs, (r) => `${r.repo}/${r.run_id}/${r.run_attempt}`).values()].filter((tools) =>
    tools.every((r) => !r.partial),
  )
  const middle = (count: (r: RunRow) => number): number | null =>
    ranked(
      whole.map((tools) => tools.reduce((sum, r) => sum + count(r), 0)),
      0.5,
    )
  return { tests: middle((r) => r.totals.tests + r.carried), specs: middle((r) => r.specs) }
}

const trendDay = ([day, of]: [string, RunRow[]]): TrendDay => ({
  day,
  at: `${day}T00:00:00Z`,
  runs: of.length,
  failed_runs: of.filter(isFailed).length,
  ...figures(of),
  ...sizeOf(of),
})

const trendOf = (runs: readonly RunRow[]): TrendDay[] =>
  [...grouped(runs, (r) => r.at.slice(0, 10))].toSorted(([a], [b]) => (a < b ? -1 : 1)).map(trendDay)

const distinct = (values: readonly string[]): string[] => [...new Set(values)].filter(Boolean).toSorted()

const facetsOf = (runs: readonly RunRow[]): Facets => ({
  frameworks: distinct(runs.map((r) => r.framework)),
  branches: distinct(runs.map((r) => r.branch)),
  projects: distinct(runs.flatMap((r) => r.projects)),
  tags: distinct(runs.flatMap((r) => r.tags)),
  os: distinct(runs.flatMap((r) => r.os)),
  actors: distinct(runs.map((r) => r.actor)),
})

/** The runs of the sample data as the server would narrow them, with every figure counted again; only two given dates are a time range, because a span back from now would leave none. */
export const narrowFleet = (fleet: E2EFleet, by: By): E2EFleet => {
  const from = by.until ? Date.parse(by.since ?? '') : -Infinity
  const to = by.until ? Date.parse(by.until) : Infinity
  const here = fleet.runs.filter(
    (r) => (!by.repo || r.repo === by.repo) && Date.parse(r.at) >= from && Date.parse(r.at) < to,
  )
  const runs = here.filter(
    (r) =>
      has([r.framework], by.framework) &&
      has([r.branch], by.branch) &&
      has(r.projects, by.project) &&
      has(r.tags, by.tag) &&
      has(r.os, by.os) &&
      has([r.actor], by.actor),
  )
  return {
    ...fleet,
    ...figures(runs),
    runs,
    run_count: runs.length,
    trend: trendOf(runs),
    facets: facetsOf(here),
    coverage: {
      ...fleet.coverage,
      repos: by.repo ? 1 : fleet.coverage.repos,
      runs: runs.length,
      runs_limited: runs.filter((r) => r.limited).length,
      runs_missing_shards: runs.filter((r) => (r.shards?.missing.length ?? 0) > 0).length,
    },
  }
}

/** One page of the runs of the sample data, beside the figures of all of them. */
export const pageOfFleet = (fleet: E2EFleet, by: By): E2EFleet => {
  const all = narrowFleet(fleet, by)
  const { page, next } = cut(all.runs, by)
  return { ...all, runs: page, next }
}

const outcomeOf = (r: RunRow): Outcome => {
  if (isFailed(r)) return 'failed'
  if (isFlaky(r)) return 'flaky'
  return r.totals.passed > 0 ? 'passed' : 'skipped'
}

const suiteOf = (runs: readonly [RunRow, ...RunRow[]]): SuiteStat => {
  const [newest] = runs
  const whole = runs.find((r) => !r.partial)
  const telling = runs.filter((r) => r.totals.flaky !== null)
  const failed = runs.filter(isFailed).length
  const { flaky_rate, p50_ms, p95_ms } = figures(runs)
  return {
    repo: newest.repo,
    framework: newest.framework,
    runs: runs.length,
    failed,
    flaky: telling.length > 0 ? telling.filter(isFlaky).length : null,
    failure_rate: part(failed, runs.length) ?? 0,
    flaky_rate,
    p50_ms,
    p95_ms,
    tests: whole ? whole.totals.tests + whole.carried : null,
    last_outcome: outcomeOf(newest),
    last_at: newest.at,
    last_run_id: newest.run_id,
    last_run_attempt: newest.run_attempt,
  }
}

/** The suites of the sample data, counted from its runs. */
export const narrowSuites = (_: E2ESuites, by: By, fleet: E2EFleet): E2ESuites => {
  const { runs, coverage } = narrowFleet(fleet, by)
  const newestFirst = runs.toSorted((a, b) => Date.parse(b.at) - Date.parse(a.at))
  const suites = [...grouped(newestFirst, (r) => `${r.repo}/${r.framework}`).values()]
    .flatMap(([first, ...rest]) => (first ? [suiteOf([first, ...rest])] : []))
    .toSorted(
      (a, b) => b.failed - a.failed || b.failure_rate - a.failure_rate || (b.p95_ms ?? 0) - (a.p95_ms ?? 0),
    )
  const { page, next } = cut(suites, by)
  return { suites: page, total: suites.length, coverage, next }
}

const coverageOf = ({ repo, framework, project }: By, fleet: E2EFleet): Coverage =>
  narrowFleet(fleet, {
    repo,
    ...(framework ? { framework } : {}),
    ...(project ? { project } : {}),
  }).coverage

const inRow = (row: { repo: string; framework: string }, by: By): boolean =>
  (!by.repo || row.repo === by.repo) && has([row.framework], by.framework)

/** The files of the sample data by repository, stack and project. */
export const narrowSpecs = (list: E2ESpecs, by: By, fleet: E2EFleet): E2ESpecs => {
  const specs = list.specs.filter((s) => inRow(s, by) && has(s.projects, by.project))
  const { page, next } = cut(specs, by)
  return { ...list, specs: page, total: specs.length, coverage: coverageOf(by, fleet), next }
}

const slowerFirst = (a: TestStat, b: TestStat): number => (b.p95_ms ?? 0) - (a.p95_ms ?? 0)

/** The tests of the sample data by repository, stack, project, file, text and band, slowest first when asked: a sample can hold its tests once for two orders. */
export const narrowTests = (list: E2ETests, by: By, fleet: E2EFleet): E2ETests => {
  const text = (by.q ?? '').toLowerCase()
  const inOrder =
    by.sort === 'slowest' ? list.tests.filter((t) => t.p95_ms !== null).toSorted(slowerFirst) : list.tests
  const found = inOrder.filter(
    (t) =>
      inRow(t, by) &&
      has([t.project], by.project) &&
      has([t.spec], by.spec) &&
      [t.spec, ...t.title_path].join(' ').toLowerCase().includes(text),
  )
  const tests = found.filter((t) => !by.severity || t.severity === by.severity)
  const severity: Severity = { often: 0, sometimes: 0, rarely: 0 }
  for (const band of flakyBands) severity[band] = found.filter((t) => t.severity === band).length
  const { page, next } = cut(tests, by)
  return {
    ...list,
    tests: page,
    total: tests.length,
    severity: list.severity ? severity : null,
    failing: list.failing
      ? {
          still: tests.filter((t) => !isAside(t) && t.last_outcome === 'failed').length,
          quarantined: tests.filter(isAside).length,
        }
      : null,
    coverage: coverageOf(by, fleet),
    next,
  }
}

/** The errors of the sample data by repository and stack. */
export const narrowErrors = (list: E2EErrors, by: By, fleet: E2EFleet): E2EErrors => {
  const errors = list.errors.filter(
    (e) => (!by.repo || e.repo === by.repo) && has(e.frameworks, by.framework),
  )
  const { page, next } = cut(errors, by)
  return {
    ...list,
    errors: page,
    total: errors.length,
    failures: errors.reduce((sum, e) => sum + e.count, 0),
    coverage: coverageOf(by, fleet),
    next,
  }
}
