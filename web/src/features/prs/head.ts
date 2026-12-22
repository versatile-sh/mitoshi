import { useRunsQuery } from '../../api/api'
import type { RunSummary } from '../../model/types'
import { usePrRunsQuery } from './api'
import { commitRuns, inConflict, noRunReason, pickRun, ranOnHead, withHeadRuns } from './pipeline'
import type { PrContext, PrDetail, PrRuns } from './types'

/** Why no workflow ran on the latest commit, and the last run of the branch: undefined while it loads, null when there is none. */
export type SilentHead = { reason: string; last: RunSummary | null | undefined }

/** What the page says about a latest commit without CI: null when a workflow ran there or this repository runs none, undefined until that is known. */
export const silentHead = (
  data: PrDetail,
  context: PrContext | undefined,
  branch: { runs: PrRuns | undefined; failed: boolean; hasActions: boolean },
): SilentHead | null | undefined => {
  if (ranOnHead(data)) return null
  const last = branch.runs
    ? (pickRun(branch.runs.commits.map(commitRuns)) ?? null)
    : branch.failed
      ? null
      : undefined
  const known = Boolean(last) || (branch.hasActions && data.pr.state === 'open' && inConflict(context))
  if (known) return { reason: noRunReason(data.pr, context), last }
  return last === undefined ? undefined : null
}

type Head = { detail: PrDetail; silent: SilentHead | null | undefined; followed: RunSummary[] | undefined }

/** The latest commit of a pull request with the runs its branch has there; the runs of the branch are only read when no check names one. */
export const useHead = (
  key: { repo: string; number: number },
  read: PrDetail | undefined,
  context: PrContext | undefined,
): Head | undefined => {
  const followed = useRunsQuery({ repo: key.repo })
  const branch = usePrRunsQuery(key, { skip: read === undefined || ranOnHead(read) })
  if (read === undefined) return undefined
  const detail = withHeadRuns(read, branch.currentData)
  const silent = silentHead(detail, context, {
    runs: branch.currentData,
    failed: branch.isError,
    hasActions: (followed.data?.length ?? 0) > 0,
  })
  return { detail, silent, followed: followed.data }
}
