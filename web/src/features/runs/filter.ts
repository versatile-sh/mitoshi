import type { StatusFilter } from '../../app/uiSlice'
import { isFailedItem } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'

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

export const matchesSearch = (r: RunSummary, q: string): boolean => {
  const s = q.trim().toLowerCase()
  if (!s) return true
  return [r.title, r.workflow, r.branch, r.actor, r.event, String(r.id)].some((v) =>
    v?.toLowerCase().includes(s),
  )
}

export const filterRuns = (runs: RunSummary[], f: StatusFilter, q: string): RunSummary[] =>
  runs.filter((r) => matchesStatus(r, f) && matchesSearch(r, q))
