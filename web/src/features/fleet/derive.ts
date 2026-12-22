import { inTimeRange, type TimeRange } from '../../app/range'
import { matchesRun, type Variables } from '../../app/variables'
import { median } from '../../lib/stats'
import { isFailedItem } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import type { Facets, FleetData, WorkflowStat } from './types'

export const isLocalRepo = (repo: string): boolean => repo.startsWith('local/')

export const isFailed = (r: RunSummary): boolean => isFailedItem(r)

const stamp = (iso: string): number => {
  const t = Date.parse(iso)
  return Number.isFinite(t) ? t : 0
}

export const newestFirst = (runs: RunSummary[]): RunSummary[] =>
  runs.toSorted((a, b) => stamp(b.created_at) - stamp(a.created_at))

/** What the server answered for one repository: its runs, or null and what went wrong. */
export type RunList = { repo: string; runs: RunSummary[] | null; error?: unknown }

/** The answers of the repositories as one: their runs and the repositories without an answer, or what went wrong when none of them could be read. */
export const joinLists = (lists: readonly RunList[]): { data: FleetData } | { error: unknown } => {
  const missing = lists.filter((l) => l.runs === null)
  const error = missing.length === lists.length ? missing[0]?.error : undefined
  if (error) return { error }
  return {
    data: {
      runs: newestFirst(lists.flatMap((l) => l.runs ?? [])),
      unreachable: missing.map((l) => l.repo),
    },
  }
}

export const scopeRuns = (
  runs: RunSummary[],
  vars: Variables,
  time: TimeRange | null,
  now: number,
): RunSummary[] =>
  runs.filter((r) => matchesRun(r, vars) && (time === null || inTimeRange(r.created_at, time, now)))

export const recentFailures = (runs: RunSummary[], limit: number): RunSummary[] =>
  newestFirst(runs.filter(isFailed)).slice(0, limit)

export const slowestWorkflows = (runs: RunSummary[], limit: number): WorkflowStat[] => {
  const groups = new Map<string, RunSummary[]>()
  for (const r of runs) {
    if (r.status !== 'completed') continue
    const key = `${r.repo}\u0000${r.workflow}`
    const group = groups.get(key)
    if (group) group.push(r)
    else groups.set(key, [r])
  }
  const stats: WorkflowStat[] = []
  for (const group of groups.values()) {
    const last = newestFirst(group)[0]
    if (!last) continue
    const durations = group.map((r) => r.duration_s)
    stats.push({
      repo: last.repo,
      workflow: last.workflow,
      runs: group.length,
      p50_s: median(durations),
      max_s: Math.max(...durations),
      last,
    })
  }
  return stats.toSorted((a, b) => b.p50_s - a.p50_s).slice(0, limit)
}

const uniq = (xs: (string | undefined)[]): string[] =>
  [...new Set(xs.filter((x): x is string => Boolean(x)))].toSorted((a, b) => a.localeCompare(b))

export const facets = (runs: RunSummary[]): Facets => ({
  workflow: uniq(runs.map((r) => r.workflow)),
  branch: uniq(runs.map((r) => r.branch)),
  event: uniq(runs.map((r) => r.event)),
  actor: uniq(runs.map((r) => r.actor)),
})

export type Totals = { runs: number; failed: number; failureRate: number | null; p50_s: number | null }

export const totalsOf = (runs: RunSummary[]): Totals => {
  const done = runs.filter((r) => r.status === 'completed')
  const failed = done.filter(isFailed).length
  return {
    runs: runs.length,
    failed,
    failureRate: done.length ? (100 * failed) / done.length : null,
    p50_s: done.length ? median(done.map((r) => r.duration_s)) : null,
  }
}

/** The colour class for a success rate: green from 90, amber from 70, red below, muted when unknown. */
export const rateTone = (v: number | null): string =>
  v === null ? 'muted' : v >= 90 ? 'is-ok' : v >= 70 ? 'is-warn' : 'is-bad'
