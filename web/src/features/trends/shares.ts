import type { QueueGroup, RunnerStat } from '../../model/types'
import type { ShareDatum } from '../../ui'

const sumBy = <T>(items: readonly T[], key: (t: T) => string, value: (t: T) => number): ShareDatum[] => {
  const totals = new Map<string, number>()
  for (const t of items) totals.set(key(t), (totals.get(key(t)) ?? 0) + value(t))
  return [...totals].map(([k, v]) => ({ key: k, label: k, value: v }))
}

/** Jobs counted per runner operating system. */
export const jobsByOs = (runners: readonly RunnerStat[]): ShareDatum[] =>
  sumBy(runners, (r) => r.os || 'unknown', (r) => r.jobs)

/** Runner seconds spent per runner. */
export const runnerTime = (runners: readonly RunnerStat[]): ShareDatum[] =>
  runners.map((r) => ({ key: `${r.runner}/${r.os}`, label: r.runner, value: r.runner_s }))

/** Jobs started per runner label. */
export const jobsByLabel = (labels: readonly QueueGroup[]): ShareDatum[] =>
  labels.map((g) => ({ key: g.label, label: g.label, value: g.jobs }))
