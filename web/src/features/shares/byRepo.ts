import type { RunSummary } from '../../model/types'
import { isFailedItem } from '../../model/conclusion'
import type { ShareDatum } from '../../ui'

/** Failed and timed-out runs counted per repository, for a share chart. */
export const failuresByRepo = (runs: readonly RunSummary[]): ShareDatum[] => {
  const counts = new Map<string, number>()
  for (const r of runs) if (isFailedItem(r)) counts.set(r.repo, (counts.get(r.repo) ?? 0) + 1)
  return [...counts].map(([repo, value]) => ({ key: repo, label: repo, value }))
}
