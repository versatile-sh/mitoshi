import { refClassOf } from '../../lib/refClass'
import { DEPENDABOT, streamOf } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'
import { isFailed, newestFirst } from '../fleet/derive'

/** One workflow on one branch with a failed run in the range: its newest failure, how many failed in a row up to it and since when; `open` while no run passed after it.
 * The updates of Dependabot in one repository share a row: `updates` says how many of them it stands for. */
export type Trouble = {
  key: string
  run: RunSummary
  open: boolean
  streak: number
  since: string
  updates?: number
}

const laneOf = (r: RunSummary): string => [r.repo, streamOf(r), r.branch ?? ''].join('\n')

const passed = (r: RunSummary): boolean => r.status === 'completed' && r.conclusion === 'success'

const idOf = (r: RunSummary): string => `${r.repo}/${r.id}/${r.attempt}`

const isDefault = (t: Trouble): boolean => refClassOf(t.run) === 'default'

const troubleOf = (key: string, run: RunSummary, lane: readonly RunSummary[]): Trouble => {
  const at = lane.findIndex((r) => idOf(r) === idOf(run))
  const before = lane.slice(at)
  const end = before.findIndex(passed)
  const row = end < 0 ? before : before.slice(0, end)
  return {
    key,
    run,
    open: !lane.slice(0, at).some(passed),
    streak: row.length,
    since: row[row.length - 1]?.created_at ?? run.created_at,
  }
}

const inOneRow = (all: readonly Trouble[]): Trouble[] => {
  const rows = new Map<string, Trouble>()
  for (const t of all) {
    const key = t.run.workflow === DEPENDABOT ? [t.run.repo, DEPENDABOT, t.open].join('\n') : t.key
    const first = rows.get(key)
    rows.set(key, first ? { ...first, updates: (first.updates ?? 1) + 1 } : t)
  }
  return [...rows.values()]
}

/** What needs a look, most urgent first: what is still failing, the default branch before the others, and then what failed and has passed since.
 * `held` is every run read, so a row of failures that began before the range is counted whole; cancelled and skipped runs say nothing either way. */
export const needsAttention = (
  runs: readonly RunSummary[],
  held: readonly RunSummary[] = runs,
): Trouble[] => {
  const newest = new Map<string, RunSummary>()
  for (const r of newestFirst(runs.filter(isFailed))) if (!newest.has(laneOf(r))) newest.set(laneOf(r), r)
  const lanes = new Map<string, RunSummary[]>()
  for (const r of newestFirst(held.filter((h) => isFailed(h) || passed(h)))) {
    const key = laneOf(r)
    if (newest.has(key)) lanes.set(key, [...(lanes.get(key) ?? []), r])
  }
  return inOneRow(
    [...newest]
      .map(([key, run]) => troubleOf(key, run, lanes.get(key) ?? [run]))
      .toSorted(
        (a, b) =>
          Number(b.open) - Number(a.open) ||
          (a.open ? Number(isDefault(b)) - Number(isDefault(a)) : 0) ||
          Date.parse(b.run.created_at) - Date.parse(a.run.created_at),
      ),
  )
}
