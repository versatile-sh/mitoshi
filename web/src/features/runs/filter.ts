import type { RunStatus } from '../../app/route'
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

export const filterRuns = (runs: RunSummary[], f: StatusFilter, q: string): RunSummary[] =>
  runs.filter((r) => matchesStatus(r, f) && matchesSearch(r, q))

const STATUSES: readonly { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'failed', label: 'Failed' },
  { value: 'success', label: 'Passed' },
]

const UNKNOWN = '\u2007'.repeat(4)

/** The choices of the status filter, each with how many of the runs it shows; a `narrow` bar has no room for the numbers.
 * Before the first answer the place of the number stays free, so that nothing moves when it comes. */
export const statusOptions = (
  runs: readonly RunSummary[] | undefined,
  narrow = false,
): { value: StatusFilter; label: string }[] => {
  const countOf = (f: StatusFilter): string =>
    runs ? ` ${runs.filter((r) => matchesStatus(r, f)).length}` : UNKNOWN
  return STATUSES.map(({ value, label }) => ({
    value,
    label: narrow || value === 'all' ? label : label + countOf(value),
  }))
}

/** The runs that still go first, the others after them, each in the order they had. */
export const activeFirst = (runs: readonly RunSummary[]): RunSummary[] => [
  ...runs.filter((r) => r.status !== 'completed'),
  ...runs.filter((r) => r.status === 'completed'),
]
