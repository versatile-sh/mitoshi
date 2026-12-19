import type { RunSummary } from '../../model/types'

export type FleetData = { runs: RunSummary[]; unreachable: string[] }

export type WorkflowStat = {
  repo: string
  workflow: string
  runs: number
  p50_s: number
  max_s: number
  last: RunSummary
}

export type Facets = { workflow: string[]; branch: string[]; event: string[]; actor: string[] }
