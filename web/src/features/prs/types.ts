import type { Conclusion, Finding, Freshness, RunSummary, Status } from '../../model/types'

/** Most pull requests the server returns for one repository in one call. */
export const OPEN_PRS_LIMIT = 100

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

/** How many checks ended how, and the names of the required ones that failed. */
export type CheckTally = Omit<CheckRollup, 'state'>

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

/** One page of pull requests, newest updated first; `next` is the opaque cursor of the following page. */
export type PrPage = Freshness & { prs: PrSummary[]; has_more: boolean; next?: string }

/** Real totals of a repository: `closed` counts closed and merged. */
export type PrCounts = Freshness & { open: number; closed: number; all: number }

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

/** Aggregated cost and resource use of the latest runs on the head commit. */
export type PrTotals = {
  wall_s: number
  queue_s: number
  runner_s: number
  billed_min: number
  cost_usd: number | null
  cpu_avg: number
  cpu_p95: number
  mem_peak: number
  mem_peak_pct: number
  read_bytes: number
  write_bytes: number
  has_samples: boolean
}

export type PrJob = {
  job_id: number
  name: string
  status: Status
  conclusion?: Conclusion
  duration_s: number
  progress_pct?: number
}

export type PrWorkflow = {
  run_id: number
  attempt: number
  workflow: string
  status: Status
  conclusion?: Conclusion
  duration_s: number
  jobs_done: number
  jobs_total: number
  progress_pct?: number
  jobs: PrJob[]
}

export type PrFinding = Finding & { run_id: number; attempt: number }

/** Pull request dashboard payload; every field after `checks` is optional so older servers still render. */
export type PrDetail = Freshness & {
  pr: PrSummary
  runs: RunSummary[]
  checks: Check[]
  summary?: PrTotals
  workflows?: PrWorkflow[]
  findings?: PrFinding[]
}

/** One commit of the branch of a pull request with the runs it started, newest first; `head` marks the latest commit. */
export type PrCommit = { sha: string; subject?: string; head: boolean; runs: RunSummary[] }

/** The runs of the branch of a pull request: the latest commit first, even when nothing ran on it; `more` when GitHub has older ones. */
export type PrRuns = Freshness & { branch: string; commits: PrCommit[]; more: boolean }

export type FileStatus = 'added' | 'removed' | 'modified' | 'renamed' | 'copied' | 'changed' | 'unchanged'

/** One changed file of a pull request; `patch` is absent for binary or oversized files. */
export type PrFile = {
  filename: string
  status: FileStatus
  additions: number
  deletions: number
  changes: number
  patch?: string
  patch_truncated?: boolean
  previous_filename?: string
}

export type PrFiles = Freshness & { head_sha: string; files: PrFile[]; truncated: boolean }

export type ReviewDecision = 'APPROVED' | 'CHANGES_REQUESTED' | 'REVIEW_REQUIRED'

export type PrIssueRef = { number: number; title: string; state: string; url: string }

export type PrReview = { author: string; state: string }

export type PrLabel = { name: string; color: string }

/** Closing issues, review state, description, labels and size of a pull request; `available` is false when the host could not answer. */
export type PrContext = Freshness & {
  available: boolean
  review_decision?: string
  mergeable?: string
  merge_state?: string
  closing: PrIssueRef[]
  reviews: PrReview[]
  body?: string
  body_truncated?: boolean
  body_html?: string
  labels?: PrLabel[]
  commits?: number
  additions?: number
  deletions?: number
  changed_files?: number
  created_at?: string
}
