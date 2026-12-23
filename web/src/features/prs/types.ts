import type { Conclusion, Freshness, RunSummary, Status } from '../../model/types'

/** Most pull requests the server returns for one repository in one call. */
export const OPEN_PRS_LIMIT = 100

/** How many closed pull requests one page holds: GitHub answers for these within about a second. */
export const CLOSED_PRS_LIMIT = 50

export type PrState = 'open' | 'closed' | 'merged'
export type RollupState = 'success' | 'failure' | 'running' | 'pending' | 'neutral' | 'unknown'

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
  created_at?: string
  updated_at: string
  head_sha: string
  checks: CheckRollup
  /** What GitHub says of its reviews: `NONE` when no rule asks for one, absent when nobody asked GitHub. */
  review_decision?: string
  /** `CONFLICTING` when it cannot merge as it is; absent when nobody asked GitHub. */
  mergeable?: string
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

/** A pull request with the runs and the checks of its latest commit. */
export type PrDetail = Freshness & {
  pr: PrSummary
  runs: RunSummary[]
  checks: Check[]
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
