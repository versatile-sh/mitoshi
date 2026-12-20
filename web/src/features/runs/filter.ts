import type { RunStatus } from '../../app/route'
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

export const matchesSearch = (r: RunSummary, q: string): boolean => {
  const s = q.trim().toLowerCase()
  if (!s) return true
  return [r.title, r.workflow, r.branch, r.actor, r.event, String(r.id)].some((v) =>
    v?.toLowerCase().includes(s),
  )
}

export const filterRuns = (runs: RunSummary[], f: StatusFilter, q: string): RunSummary[] =>
  runs.filter((r) => matchesStatus(r, f) && matchesSearch(r, q))

const runKey = (r: RunSummary): string => `${r.repo}\u0000${r.id}\u0000${r.attempt}`

const stamp = (iso: string): number => {
  const t = Date.parse(iso)
  return Number.isFinite(t) ? t : 0
}

/** Runs of several repositories as one list: duplicates dropped, running runs first, then newest first. */
export const mergeRuns = (lists: RunSummary[][]): RunSummary[] => {
  const seen = new Map<string, RunSummary>()
  for (const r of lists.flat()) seen.set(runKey(r), r)
  return [...seen.values()].toSorted((a, b) => {
    const live = Number(b.status !== 'completed') - Number(a.status !== 'completed')
    return live !== 0 ? live : stamp(b.created_at) - stamp(a.created_at)
  })
}
