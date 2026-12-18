import type { Tone } from '../../ui'
import type { RunSummary } from '../../model/types'
import type { Check, CheckRollup, PrState, PrSummary } from './types'

export type PrView = 'open' | 'closed' | 'all'

export const matchesView = (state: PrState, view: PrView): boolean =>
  view === 'all' || (view === 'open' ? state === 'open' : state !== 'open')

export const selectPrs = (prs: PrSummary[], repo: string, view: PrView): PrSummary[] =>
  prs
    .filter((p) => p.repo === repo && matchesView(p.state, view))
    .toSorted((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))

export const viewCounts = (prs: PrSummary[], repo: string): Record<PrView, number> => ({
  open: selectPrs(prs, repo, 'open').length,
  closed: selectPrs(prs, repo, 'closed').length,
  all: selectPrs(prs, repo, 'all').length,
})

export type RollupPart = { tone: Tone; count: number; label: string }

export const rollupParts = (r: CheckRollup): RollupPart[] => [
  { tone: 'ok', count: r.success, label: 'passed' },
  { tone: 'danger', count: r.failure, label: 'failed' },
  { tone: 'accent', count: r.running, label: 'running' },
  { tone: 'info', count: r.queued, label: 'queued' },
  { tone: 'neutral', count: r.skipped + r.cancelled, label: 'skipped or cancelled' },
]

export const rollupText = (r: CheckRollup): string => `${r.success}/${r.total}`

export const rollupSummary = (r: CheckRollup): string => {
  if (r.total === 0) return 'No checks reported yet'
  const parts = rollupParts(r)
    .filter((p) => p.count > 0)
    .map((p) => `${p.count} ${p.label}`)
  return `${r.total} checks: ${parts.join(', ')}`
}

export type CheckGroup = {
  key: string
  label: string
  run: RunSummary | null
  checks: Check[]
  failing: number
}

const isFailing = (c: Check): boolean =>
  c.status === 'completed' && (c.conclusion === 'failure' || c.conclusion === 'timed_out')

export const groupChecks = (checks: Check[], runs: RunSummary[]): CheckGroup[] => {
  const byRun = new Map(runs.map((r) => [r.id, r]))
  const groups = new Map<string, CheckGroup>()
  for (const c of checks) {
    const run = c.run_id === undefined ? null : (byRun.get(c.run_id) ?? null)
    const key = run ? `run:${run.id}` : `app:${c.app}`
    const label = run ? run.workflow : c.app || 'Other checks'
    const g = groups.get(key) ?? { key, label, run, checks: [], failing: 0 }
    g.checks.push(c)
    if (isFailing(c)) g.failing += 1
    groups.set(key, g)
  }
  const sorted = [...groups.values()]
  for (const g of sorted)
    g.checks.sort((a, b) => Number(isFailing(b)) - Number(isFailing(a)) || a.name.localeCompare(b.name))
  return sorted.toSorted((a, b) => Number(b.failing > 0) - Number(a.failing > 0))
}
