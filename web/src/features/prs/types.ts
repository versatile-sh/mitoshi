import type { Conclusion, RunSummary, Status } from '../../model/types'

export type PrState = 'open' | 'closed' | 'merged'
export type RollupState = 'success' | 'failure' | 'running' | 'pending' | 'neutral'

export type CheckRollup = {
  total: number
  success: number
  failure: number
  running: number
  queued: number
  skipped: number
  cancelled: number
  state: RollupState
  required_failing: string[]
}

export type PrSummary = {
  repo: string
  number: number
  title: string
  author: string
  branch: string
  base: string
  state: PrState
  draft: boolean
  url: string
  updated_at: string
  head_sha: string
  checks: CheckRollup
}

export type Check = {
  id: number
  name: string
  app: string
  status: Status
  conclusion?: Conclusion
  started_at?: string
  completed_at?: string
  duration_s: number
  url: string
  run_id?: number
  job_id?: number
  required: boolean
  annotations_count: number
}

export type PrDetail = { pr: PrSummary; runs: RunSummary[]; checks: Check[] }
