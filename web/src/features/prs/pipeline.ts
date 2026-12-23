import type { RunKey } from '../../api/api'
import type { Conclusion, RunSummary, Status } from '../../model/types'
import { jobRank } from './derive'
import type { PrCommit, PrContext, PrDetail, PrRuns, PrSummary } from './types'

/** Commits shown before the older ones fold behind one row. */
export const COMMITS_SHOWN = 8

/** The runs of one commit: `main` has one run for each workflow, `rest` the ones that were cancelled, skipped or run again. */
export type CommitRuns = PrCommit & { main: RunSummary[]; rest: RunSummary[] }

const neverRan = (r: RunSummary): boolean => r.conclusion === 'cancelled' || r.conclusion === 'skipped'

const rank = (r: RunSummary): number => (r.conclusion === 'skipped' ? 5 : jobRank(r.status, r.conclusion))

const byState = (a: RunSummary, b: RunSummary): number =>
  rank(a) - rank(b) || a.workflow.localeCompare(b.workflow, undefined, { numeric: true })

/** Picks for each workflow of a commit the newest run that did something, and leaves the others apart. */
export const commitRuns = (c: PrCommit): CommitRuns => {
  const picked = new Map<string, RunSummary>()
  for (const r of c.runs) {
    const had = picked.get(r.workflow)
    if (!had || (neverRan(had) && !neverRan(r))) picked.set(r.workflow, r)
  }
  const main = [...picked.values()].toSorted(byState)
  const ids = new Set(main.map((r) => r.id))
  return { ...c, main, rest: c.runs.filter((r) => !ids.has(r.id)) }
}

/** The state of a commit is the one of its worst run, and a cancelled run is worse than one that passed; null when nothing ran. */
export const commitState = (c: CommitRuns): { status: Status; conclusion: Conclusion | undefined } | null => {
  const worst = c.main[0]
  return worst ? { status: worst.status, conclusion: worst.conclusion } : null
}

/** The run a pipeline opens with: the one asked for, else the first run of the newest commit that has any. */
export const pickRun = (commits: CommitRuns[], wanted?: number): RunSummary | undefined => {
  const all = commits.flatMap((c) => [...c.main, ...c.rest])
  return all.find((r) => r.id === wanted) ?? commits.find((c) => c.main.length > 0)?.main[0]
}

/** What a run of the pipeline is asked with: its latest attempt. */
export const latestAttempt = (repo: string, id: number): RunKey => ({ repo, id, attempt: 0 })

/** True when a workflow of GitHub Actions ran, or runs, on the latest commit. */
export const ranOnHead = (detail: PrDetail): boolean =>
  detail.runs.length > 0 ||
  (detail.workflows?.length ?? 0) > 0 ||
  detail.checks.some((c) => c.run_id !== undefined)

/** The detail with the runs of its latest commit, taken from the branch when the detail came without them. */
export const withHeadRuns = (detail: PrDetail, branch: PrRuns | undefined): PrDetail => {
  if (ranOnHead(detail)) return detail
  const runs = branch?.commits.find((c) => c.head)?.runs ?? []
  return runs.length > 0 ? { ...detail, runs: commitRuns({ sha: '', head: true, runs }).main } : detail
}

/** True when GitHub says that the branch cannot be merged because of a conflict. */
export const inConflict = (c: PrContext | undefined): boolean =>
  c?.mergeable === 'CONFLICTING' || c?.merge_state === 'DIRTY'

/** Why nothing ran on the latest commit, as far as GitHub tells. */
export const noRunReason = (pr: PrSummary, context: PrContext | undefined): string =>
  pr.state === 'open' && inConflict(context)
    ? `The branch conflicts with ${pr.base}, and GitHub starts no pull request workflow until the conflict is resolved.`
    : 'GitHub started no workflow for it. Its workflows may wait for a label, skip the files it changes or be switched off.'

/** The runs of the branch on the site that hosts the pull request. */
export const branchRunsUrl = (pr: PrSummary): string =>
  `${pr.url.replace(/\/pull\/\d+.*$/, '')}/actions?query=${encodeURIComponent(`branch:${pr.branch}`)}`
