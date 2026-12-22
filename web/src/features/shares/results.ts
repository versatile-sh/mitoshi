import type { Series, TimeBucket } from '../../lib/chart'
import type { RunSummary } from '../../model/types'
import type { ShareDatum, Tone } from '../../ui'
import { outcomeOf, type OutcomeKey } from './outcomes'

type Result = {
  key: string
  label: string
  color: string
  tone: Tone
  of: readonly OutcomeKey[]
  always: boolean
}

const RESULTS: readonly Result[] = [
  { key: 'failed', label: 'Failed', color: 'var(--failure)', tone: 'danger', of: ['failed'], always: true },
  {
    key: 'other',
    label: 'Cancelled or skipped',
    color: 'var(--muted)',
    tone: 'neutral',
    of: ['cancelled', 'skipped', 'neutral'],
    always: false,
  },
  { key: 'passed', label: 'Passed', color: 'var(--chart-passed)', tone: 'ok', of: ['passed'], always: true },
  { key: 'running', label: 'Running', color: 'var(--running)', tone: 'info', of: ['running'], always: false },
]

/** Runs counted by how they ended, in the order of the chart: failures first, so that they start on one line. */
export const resultShares = (runs: readonly RunSummary[]): ShareDatum[] => {
  const ended = runs.map(outcomeOf)
  return RESULTS.map(({ key, label, tone, of }) => ({
    key,
    label,
    tone,
    value: ended.filter((outcome) => of.includes(outcome)).length,
  }))
}

/** Runs per interval by how they ended, for a stack: failures on the baseline, where their heights compare, and the runs still going on top. Buckets are in order of time. */
export const resultSeries = (runs: readonly RunSummary[], buckets: readonly TimeBucket[]): Series[] => {
  const placed = runs.flatMap((r) => {
    const t = Date.parse(r.created_at)
    const at = buckets.findLastIndex((b) => b.start <= t)
    return at < 0 ? [] : [{ at, outcome: outcomeOf(r) }]
  })
  return RESULTS.flatMap(({ key, label, color, of, always }) => {
    const values = buckets.map(() => 0)
    let total = 0
    for (const { at, outcome } of placed)
      if (of.includes(outcome)) {
        values[at] = (values[at] ?? 0) + 1
        total += 1
      }
    return total > 0 || always ? [{ key, label, color, values, total: String(total) }] : []
  })
}
