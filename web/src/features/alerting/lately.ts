import { runName } from '../../lib/runName'
import type { RunSummary } from '../../model/types'
import { sumOf, type EffectSum } from './effect'
import { entryGroups } from './ruleList'
import type { AlertingView, Counts, Delivery, Effect } from './types'

export type FiredRule = {
  id: string
  title: string
  /** False for one that is switched off, which says what it would have flagged. */
  enabled: boolean
  counts: Counts
  sum: EffectSum
  /** The newest run it flagged. */
  last: RunSummary
}

/** The rules that flagged one of the last runs: the one that did it last comes first, then the one that did it most. */
export const firedRules = (view: AlertingView, effect: Effect): FiredRule[] =>
  entryGroups(view)
    .flatMap((g) => g.entries)
    .flatMap(({ id, title, enabled }) => {
      const counts = effect.detectors[id] ?? []
      const at = counts.findIndex((n) => (n ?? 0) > 0)
      const last = effect.runs[at]
      return last ? [{ rule: { id, title, enabled, counts, sum: sumOf(counts), last }, at }] : []
    })
    .toSorted((a, b) => a.at - b.at || b.rule.sum.flagged - a.rule.sum.flagged)
    .map(({ rule }) => rule)

const happened: Record<string, string> = {
  failure: 'A run failed',
  test: 'Test message',
  followed: 'A followed run ended',
  regression: 'A run got slower',
  finding: 'A finding was raised',
  broken_test: 'A browser test broke',
  flaky_rate: 'The flaky rate went over its limit',
  resolve: 'The workflow is green again',
}

/** What a message told, as something that happened. */
export const messageTitle = (d: Pick<Delivery, 'event'>): string => happened[d.event] ?? d.event

/** The name of the run a message is about, by its title where this page knows the run; empty for a message without one. */
export const messageRun = (
  d: Pick<Delivery, 'repo' | 'run_id' | 'workflow'>,
  runs: readonly RunSummary[],
): string => {
  if (!d.run_id || !d.repo) return ''
  const known = runs.find((r) => r.id === d.run_id && r.repo === d.repo)
  return known ? runName(known) : `${d.workflow || `run ${d.run_id}`} in ${d.repo}`
}

/** What the other side answered to a message, and after how many tries when one was not enough. */
export const messageAnswer = (d: Pick<Delivery, 'outcome' | 'status' | 'ms' | 'tries' | 'error'>): string => {
  if (d.outcome === 'sent') return `answered ${d.status} in ${d.ms} ms`
  const why = d.error ? `: ${d.error}` : ''
  return d.outcome === 'dropped'
    ? `not sent${why}`
    : `failed${why}${d.tries > 1 ? `, after ${d.tries} tries` : ''}`
}
