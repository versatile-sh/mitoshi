import { ALL_TOOLS } from './stacks'
import type { E2ERun, Totals } from './types'

const told = (counts: readonly (number | null)[]): number | null => {
  const known = counts.filter((n) => n !== null)
  return known.length > 0 ? known.reduce((sum, n) => sum + n, 0) : null
}

const sum = (counts: readonly number[]): number => counts.reduce((all, n) => all + n, 0)

/** The counts of several tools together: one that only some of them tell is theirs alone, and null when none does. */
export const addTotals = (all: readonly Totals[]): Totals => ({
  tests: sum(all.map((t) => t.tests)),
  passed: sum(all.map((t) => t.passed)),
  failed: sum(all.map((t) => t.failed)),
  flaky: told(all.map((t) => t.flaky)),
  skipped: sum(all.map((t) => t.skipped)),
  not_run: told(all.map((t) => t.not_run)),
})

/** Every tool of a run as if it was one; a test, a file and a cause keep the tool they are from, and a fact is unavailable only when no tool has it. */
export const joinRuns = (runs: readonly E2ERun[]): E2ERun => ({
  framework: ALL_TOOLS,
  version: '',
  source: '',
  status: '',
  limited: runs.every((r) => r.limited),
  unavailable: (runs[0]?.unavailable ?? []).filter((fact) => runs.every((r) => r.unavailable.includes(fact))),
  duration_ms: null,
  totals: addTotals(runs.map((r) => r.totals)),
  shards: null,
  specs: runs.flatMap((r) => r.specs),
  tests: runs.flatMap((r) => r.tests),
  global_errors: sum(runs.map((r) => r.global_errors)),
  failure_groups: runs.flatMap((r) => r.failure_groups),
  carried: [],
  tests_cut: sum(runs.map((r) => r.tests_cut)),
  specs_cut: sum(runs.map((r) => r.specs_cut)),
})
