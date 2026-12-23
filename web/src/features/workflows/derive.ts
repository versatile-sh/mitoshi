import { ratesOver } from '../../lib/rates'
import { median } from '../../lib/stats'
import { DEPENDABOT } from '../../lib/workflow'
import { hasResult } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import { workflowFile } from '../actions/derive'
import type { RepoWorkflow } from './types'

/** One row of the Workflows tab: a workflow with its runs in the range and what they add up to. */
export type WorkflowRow = {
  key: string
  name: string
  path: string | null
  disabled: boolean
  state: string
  last: RunSummary | null
  runs: RunSummary[]
  total: number
  passRate: number | null
  medianS: number | null
}

/** Whether a workflow has a file in the repository; GitHub starts some without one, such as the updates of Dependabot. */
export const hasFile = ({ name, path }: Pick<WorkflowRow, 'name' | 'path'>): boolean =>
  path === null ? name !== DEPENDABOT : workflowFile(path) !== null

const stamp = (r: RunSummary): number => {
  const t = Date.parse(r.created_at)
  return Number.isFinite(t) ? t : 0
}

const newestFirst = (runs: RunSummary[]): RunSummary[] => runs.toSorted((a, b) => stamp(b) - stamp(a))

const UPDATES = 'dynamic/dependabot/dependabot-updates'

const byName = (set: RunSummary[], name: string): RunSummary[] => set.filter((r) => r.workflow === name)

const statsOf = (runs: RunSummary[]): Pick<WorkflowRow, 'total' | 'passRate' | 'medianS'> => {
  const spans = runs.filter((r) => hasResult(r) && r.duration_s > 0).map((r) => r.duration_s)
  return {
    total: runs.length,
    passRate: ratesOver(runs).passedPct,
    medianS: spans.length === 0 ? null : median(spans),
  }
}

/** The workflows of a repository: the registered ones first read from the provider, then any that only appear in the runs. The last run is the newest of all `runs`; the counts use only `inRange`.
 * GitHub registers one workflow for all updates of Dependabot under a name that no run carries, so it goes by the name of its runs. */
export const workflowRows = (
  listed: readonly RepoWorkflow[] | undefined,
  runs: RunSummary[],
  inRange: RunSummary[],
): WorkflowRow[] => {
  const registered = (listed ?? []).map((w) => ({
    name: w.path === UPDATES ? DEPENDABOT : w.name,
    path: w.path || null,
    disabled: w.disabled,
    state: w.state,
  }))
  const known = new Set(registered.map((w) => w.name))
  const extra = [...new Set(runs.map((r) => r.workflow))]
    .filter((n) => n !== '' && !known.has(n))
    .map((name) => ({ name, path: null, disabled: false, state: 'active' }))
  const rows: WorkflowRow[] = []
  for (const w of [...registered, ...extra]) {
    const mine = newestFirst(byName(inRange, w.name))
    const stats = statsOf(mine)
    rows.push({
      name: w.name,
      path: w.path,
      disabled: w.disabled,
      state: w.state,
      key: w.path ?? w.name,
      last: newestFirst(byName(runs, w.name))[0] ?? null,
      runs: mine,
      total: stats.total,
      passRate: stats.passRate,
      medianS: stats.medianS,
    })
  }
  return rows.toSorted((a, b) => {
    if (a.disabled !== b.disabled) return Number(a.disabled) - Number(b.disabled)
    const at = a.last ? stamp(a.last) : 0
    const bt = b.last ? stamp(b.last) : 0
    return bt - at || a.name.localeCompare(b.name)
  })
}
