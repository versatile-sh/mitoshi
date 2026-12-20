import type { RunSummary } from '../../model/types'
import { isFailedItem } from '../../model/conclusion'
import type { StatusFilter } from '../../app/uiSlice'
import type { ShareDatum } from '../../ui'

export type OutcomeKey = 'passed' | 'failed' | 'cancelled' | 'skipped' | 'running' | 'neutral'

export type Outcome = ShareDatum & { key: OutcomeKey; filter: StatusFilter | null }

const LOOK: Record<OutcomeKey, Pick<Outcome, 'label' | 'tone' | 'filter'>> = {
  passed: { label: 'Passed', tone: 'ok', filter: 'success' },
  failed: { label: 'Failed', tone: 'danger', filter: 'failed' },
  cancelled: { label: 'Cancelled', tone: 'neutral', filter: null },
  skipped: { label: 'Skipped', tone: 'neutral', filter: null },
  running: { label: 'Running', tone: 'info', filter: 'running' },
  neutral: { label: 'Neutral', tone: 'neutral', filter: null },
}

const ORDER: readonly OutcomeKey[] = ['passed', 'failed', 'cancelled', 'skipped', 'running', 'neutral']

/** The bucket a run counts in: still running, failed or timed out, or its finished conclusion. */
export const outcomeOf = (r: RunSummary): OutcomeKey => {
  if (r.status !== 'completed') return 'running'
  if (isFailedItem(r)) return 'failed'
  if (r.conclusion === 'success') return 'passed'
  if (r.conclusion === 'cancelled') return 'cancelled'
  if (r.conclusion === 'skipped') return 'skipped'
  return 'neutral'
}

/** Runs counted per outcome, in a fixed order, with the status filter each one opens on the runs list. */
export const outcomeShares = (runs: readonly RunSummary[]): Outcome[] => {
  const counts = new Map<OutcomeKey, number>()
  for (const r of runs) counts.set(outcomeOf(r), (counts.get(outcomeOf(r)) ?? 0) + 1)
  return ORDER.map((key) => Object.assign({ key, value: counts.get(key) ?? 0 }, LOOK[key]))
}

/** The meter tone of a run's job progress: accent while running, then green, red or amber by how it ended. */
export const progressTone = (r: RunSummary): 'accent' | 'ok' | 'danger' | 'warn' | 'neutral' => {
  switch (outcomeOf(r)) {
    case 'running':
      return 'accent'
    case 'passed':
      return 'ok'
    case 'failed':
      return 'danger'
    case 'cancelled':
      return 'warn'
    default:
      return 'neutral'
  }
}
