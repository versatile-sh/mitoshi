import { isFailedItem } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import type { ShareDatum } from '../../ui'
import { resultShares } from './results'

/** The runs of one workflow of a repository and how they ended. */
export type WorkflowSplit = {
  key: string
  repo: string
  workflow: string
  runs: number
  failed: number
  ended: ShareDatum[]
}

/** How the runs of each workflow ended: the one with most failures first, then the one that ran most. */
export const splitByWorkflow = (runs: readonly RunSummary[]): WorkflowSplit[] => {
  const groups = new Map<string, { first: RunSummary; own: RunSummary[] }>()
  for (const r of runs) {
    const key = `${r.repo}/${r.workflow}`
    const group = groups.get(key)
    if (group) group.own.push(r)
    else groups.set(key, { first: r, own: [r] })
  }
  return [...groups]
    .map(([key, { first, own }]) => ({
      key,
      repo: first.repo,
      workflow: first.workflow,
      runs: own.length,
      failed: own.filter(isFailedItem).length,
      ended: resultShares(own),
    }))
    .toSorted((a, b) => b.failed - a.failed || b.runs - a.runs || a.key.localeCompare(b.key))
}
