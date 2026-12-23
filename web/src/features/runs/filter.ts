import type { RunStatus } from '../../app/route'
import { count } from '../../lib/format'
import { runName } from '../../lib/runName'
import { isFailedItem } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'

/** The status a runs list is filtered to; `all` shows every run. */
export type StatusFilter = 'all' | RunStatus

export const matchesStatus = (r: RunSummary, f: StatusFilter): boolean => {
  switch (f) {
    case 'running':
      return r.status !== 'completed'
    case 'failed':
      return isFailedItem(r)
    case 'success':
      return r.status === 'completed' && r.conclusion === 'success'
    default:
      return true
  }
}

const wordsOf = (r: RunSummary): (string | undefined)[] => [
  runName(r),
  r.title,
  r.repo,
  r.workflow,
  r.branch,
  r.sha,
  r.actor,
  r.event,
  r.number ? `#${r.number}` : undefined,
  String(r.id),
]

/** Whether a text is part of anything a row of the list says: the name, the repository, the workflow, the branch, the commit, the person, the event or the number. */
export const matchesSearch = (r: RunSummary, q: string): boolean => {
  const s = q.trim().toLowerCase()
  return s === '' || wordsOf(r).some((v) => v?.toLowerCase().includes(s))
}

const STATUSES: readonly { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'failed', label: 'Failed' },
  { value: 'success', label: 'Passed' },
]

/** How many runs of a list still run, failed and passed. */
export type StatusCounts = { running: number; failed: number; passed: number }

const countOf = (runs: readonly RunSummary[], status: StatusFilter): number =>
  runs.filter((r) => matchesStatus(r, status)).length

export const countsOf = (runs: readonly RunSummary[]): StatusCounts => ({
  running: countOf(runs, 'running'),
  failed: countOf(runs, 'failed'),
  passed: countOf(runs, 'success'),
})

const UNKNOWN = '\u2007'.repeat(4)

const countIn = (counts: StatusCounts, value: StatusFilter): number =>
  value === 'running' ? counts.running : value === 'failed' ? counts.failed : counts.passed

/** The choices of the status filter, each with how many runs it shows; a `narrow` bar has no room for the numbers.
 * Before the first answer the place of the number stays free, so that nothing moves when it comes. */
export const statusOptions = (
  counts: StatusCounts | undefined,
  narrow = false,
): { value: StatusFilter; label: string }[] =>
  STATUSES.map(({ value, label }) => ({
    value,
    label:
      narrow || value === 'all' ? label : label + (counts ? ` ${count(countIn(counts, value))}` : UNKNOWN),
  }))

/** The runs that still go first, the others after them, each in the order they had. */
export const activeFirst = (runs: readonly RunSummary[]): RunSummary[] => [
  ...runs.filter((r) => r.status !== 'completed'),
  ...runs.filter((r) => r.status === 'completed'),
]
