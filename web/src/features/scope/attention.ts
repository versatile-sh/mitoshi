import type { RunSummary } from '../../model/types'
import { needsAttention, type Trouble } from '../overview/attention'
import { TREND_MIN_PCT, workflowStats } from '../trends/derive'

const SLOWER_S = 10

/** A workflow whose newer runs take longer than its older ones: its usual duration over the range and by how much it grew. */
export type Slower = { workflow: string; medianS: number; pct: number }

/** One thing to look at in a repository: a workflow that fails on a branch, or one that got slower. */
export type Concern =
  | { kind: 'trouble'; key: string; trouble: Trouble }
  | { kind: 'slower'; key: string; slower: Slower }

/** The workflows that got at least 10% and 10 seconds slower inside the range, the one that lost most first. */
export const slowerWorkflows = (runs: RunSummary[]): Slower[] =>
  workflowStats(runs)
    .flatMap(({ workflow, p50, trendPct }) =>
      p50 !== null && trendPct !== null && trendPct >= TREND_MIN_PCT && (p50 * trendPct) / 100 >= SLOWER_S
        ? [{ workflow, medianS: p50, pct: trendPct }]
        : [],
    )
    .toSorted((a, b) => b.medianS * b.pct - a.medianS * a.pct)

/** What to look at in a repository, most urgent first: what still fails, what got slower, and then what failed and has passed since. */
export const concernsOf = (runs: RunSummary[]): Concern[] => {
  const troubles = needsAttention(runs).map((trouble): Concern => ({
    kind: 'trouble',
    key: trouble.key,
    trouble,
  }))
  const still = troubles.filter((c) => c.kind === 'trouble' && c.trouble.open)
  const slower = slowerWorkflows(runs).map((s): Concern => ({
    kind: 'slower',
    key: `slower/${s.workflow}`,
    slower: s,
  }))
  return [...still, ...slower, ...troubles.slice(still.length)]
}
