import type { Quarantine } from '../flaky/types'
import type { CoverageNote, FailureAge, FlakySign, Framework, Outcome, Totals } from './types'

/** One test of a comparison: `outcome` is null when only the base has the test, `base_outcome` when the base has no result of it. `from_attempt` is the earlier attempt of the run that gave the result, 0 for this one. */
export type ComparedTest = {
  id: string
  framework: Framework
  spec: string
  project: string
  title_path: string[]
  outcome: Outcome | null
  base_outcome: Outcome | null
  duration_ms: number | null
  base_duration_ms: number | null
  failure: FailureAge | null
  broken: boolean
  flaky_reasons: FlakySign[]
  added: boolean
  spec_changed: boolean
  from_attempt: number
  error: string
  quarantine: Quarantine | null
}

/** One list of a comparison: `count` is all of it, `tests` its first rows, and `partial` says that there may be more. */
export type TestDelta = { count: number; partial: boolean; tests: ComparedTest[] }

/** The failures of a tool by what the base says of them; `quarantined` has the ones that count for nothing, whatever it says, and is absent without one. */
export type FailedDelta = Record<'new' | 'known' | 'unknown' | 'fixed', TestDelta | null> & {
  quarantined?: TestDelta | null
}
export type FlakyDelta = Record<'new' | 'known' | 'unknown' | 'gone', TestDelta | null>

/** The run that a comparison was made with; `gaps` names what may hide tests of it. */
export type CompareBase = {
  run_id: number
  run_attempt: number
  run_number: number
  sha: string
  at: string
  duration_ms: number | null
  totals: Totals
  gaps: string[]
}

/** One tool of a run against its base; a list that nobody can know is null, never empty. */
export type ToolComparison = {
  framework: Framework
  base: CompareBase | null
  no_base: string
  looked: number
  gaps: string[]
  duration_ms: number | null
  totals: Totals
  failed: FailedDelta
  flaky: FlakyDelta
  added: TestDelta | null
  removed: TestDelta | null
  changed: TestDelta | null
}

/** What a run did to its tests, one entry per tool; without a tool the run has no report of them. */
export type RunComparison = {
  repo: string
  run_id: number
  run_attempt: number
  run_number: number
  workflow: string
  running: boolean
  base_branch: string
  pull_request: number
  runs: ToolComparison[]
  coverage: CoverageNote[]
  can_read_detail: boolean
}

/** The tests of the runs on the head commit of a pull request; `reading` and `looking` count the runs that are still being read. */
export type PullTests = {
  repo: string
  number: number
  sha: string
  runs: RunComparison[]
  reading: number
  looking: number
  not_read: number
}
