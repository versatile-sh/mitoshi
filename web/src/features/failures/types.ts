import type { Failure, FailureKind } from '../diagnosis/types'

export type FailureRun = { repo: string; id: number; attempt: number }

export type RunFailures = { run: FailureRun; failures: Failure[] }

/** One cause seen in several failing runs; Title and Hint come from CI output and the diagnosis. */
export type FailureCause = {
  kind: FailureKind
  title: string
  hint: string
  occurrences: number
  flaky: boolean
  runs: FailureRun[]
}
