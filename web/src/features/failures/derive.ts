import type { ShareDatum } from '../../ui'
import { kindLabel } from '../diagnosis/derive'
import type { Failure } from '../diagnosis/types'
import type { FailureCause, FailureRun, RunFailures } from './types'

const sameRun = (a: FailureRun, b: FailureRun): boolean =>
  a.repo === b.repo && a.id === b.id && a.attempt === b.attempt

const weight = (f: Failure): number => f.count ?? 1

/** Groups the failures of several runs by kind and title, the most frequent cause first. Gate failures only repeat others and are dropped. */
export const groupCauses = (results: RunFailures[]): FailureCause[] => {
  const causes = new Map<string, FailureCause>()
  for (const { run, failures } of results) {
    for (const f of failures) {
      if (f.kind === 'gate') continue
      const key = `${f.kind}\u0000${f.title}`
      const cause = causes.get(key) ?? {
        kind: f.kind,
        title: f.title,
        hint: f.hint,
        occurrences: 0,
        flaky: false,
        runs: [],
      }
      cause.occurrences += weight(f)
      cause.flaky = cause.flaky || f.flaky === true
      if (!cause.runs.some((r) => sameRun(r, run))) cause.runs.push(run)
      causes.set(key, cause)
    }
  }
  return [...causes.values()].toSorted(
    (a, b) =>
      b.runs.length - a.runs.length || b.occurrences - a.occurrences || a.title.localeCompare(b.title),
  )
}

/** Failure occurrences per cause kind, flaky causes counted apart, as the segments of a share chart. */
export const causeShares = (causes: readonly FailureCause[]): ShareDatum[] => {
  const totals = new Map<string, ShareDatum>()
  for (const c of causes) {
    const key = c.flaky ? 'flaky' : c.kind
    const row =
      totals.get(key) ??
      (c.flaky
        ? { key, label: 'Flaky', value: 0, tone: 'warn' as const }
        : { key, label: kindLabel[c.kind], value: 0 })
    row.value += c.occurrences
    totals.set(key, row)
  }
  return [...totals.values()]
}
