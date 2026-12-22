import { asRecord, list, num, numOrNull, str, texts, type Json } from '../../model/read'
import { readFramework, readReport, readTestRow, readTotals } from './read'
import type {
  CompareBase,
  ComparedTest,
  PullTests,
  RunComparison,
  TestDelta,
  ToolComparison,
} from './compareTypes'
import type { Framework } from './types'

const test = (o: Json, framework: Framework): ComparedTest => {
  const row = readTestRow(o, framework)
  const { id, spec, project, title_path, outcome, duration_ms, failure, broken, flaky_reasons } = row
  const before = readTestRow({ outcome: o['base_outcome'] })
  return {
    id,
    framework,
    spec,
    project,
    title_path,
    outcome: o['outcome'] ? outcome : null,
    base_outcome: o['base_outcome'] ? before.outcome : null,
    duration_ms,
    base_duration_ms: numOrNull(o['base_duration_ms']),
    failure,
    broken,
    flaky_reasons,
    added: o['added'] === true,
    spec_changed: o['spec_changed'] === true,
    from_attempt: row.from_attempt,
    error: str(o['error']),
    quarantine: row.quarantine,
  }
}

const deltaOf =
  (framework: Framework) =>
  (v: unknown): TestDelta | null => {
    if (v === null || v === undefined) return null
    const o = asRecord(v)
    return {
      count: num(o['count']),
      partial: o['partial'] === true,
      tests: list(o['tests']).map((t) => test(t, framework)),
    }
  }

const base = (v: unknown): CompareBase | null => {
  if (v === null || v === undefined) return null
  const o = asRecord(v)
  return {
    run_id: num(o['run_id']),
    run_attempt: num(o['run_attempt']),
    run_number: num(o['run_number']),
    sha: str(o['sha']),
    at: str(o['at']),
    duration_ms: numOrNull(o['duration_ms']),
    totals: readTotals(o['totals']),
    gaps: texts(o['gaps']),
  }
}

const tool = (o: Json): ToolComparison => {
  const failed = asRecord(o['failed'])
  const flaky = asRecord(o['flaky'])
  const framework = readFramework(o['framework'])
  const delta = deltaOf(framework)
  return {
    framework,
    base: base(o['base']),
    no_base: str(o['no_base']),
    looked: num(o['looked']),
    gaps: texts(o['gaps']),
    duration_ms: numOrNull(o['duration_ms']),
    totals: readTotals(o['totals']),
    failed: {
      new: delta(failed['new']),
      known: delta(failed['known']),
      unknown: delta(failed['unknown']),
      fixed: delta(failed['fixed']),
      quarantined: delta(failed['quarantined']),
    },
    flaky: {
      new: delta(flaky['new']),
      known: delta(flaky['known']),
      unknown: delta(flaky['unknown']),
      gone: delta(flaky['gone']),
    },
    added: delta(o['added']),
    removed: delta(o['removed']),
    changed: delta(o['changed']),
  }
}

/** Reads what one run did to its tests; a list the server does not know stays null and is never empty. */
export const readComparison = (body: unknown): RunComparison => {
  const o = asRecord(body)
  const { repo, run_id, run_attempt, coverage, can_read_detail } = readReport({ ...o, runs: [] })
  return {
    repo,
    run_id,
    run_attempt,
    run_number: num(o['run_number']),
    workflow: str(o['workflow']),
    running: o['running'] === true,
    base_branch: str(o['base_branch']),
    pull_request: num(o['pull_request']),
    runs: list(o['runs']).map(tool),
    coverage,
    can_read_detail,
  }
}

/** Reads the tests of the runs on the head commit of a pull request. */
export const readPullTests = (body: unknown): PullTests => {
  const o = asRecord(body)
  return {
    repo: str(o['repo']),
    number: num(o['number']),
    sha: str(o['sha']),
    runs: list(o['runs']).map(readComparison),
    reading: num(o['reading']),
    looking: num(o['looking']),
    not_read: num(o['not_read']),
  }
}
